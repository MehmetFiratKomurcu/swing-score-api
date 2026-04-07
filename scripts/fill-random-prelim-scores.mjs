#!/usr/bin/env node
/**
 * Fills prelim ballots with random but API-valid scores for a competition.
 *
 * - Mix & match (random_partner): each judge only gets targets matching votes_for_prelim
 *   (lead judges → lead competitors only, follow judges → follows only).
 * - YES and ALT picks are disjoint per judge (required by unique prelim_scores constraints).
 *
 * Usage:
 *   node scripts/fill-random-prelim-scores.mjs <competition-uuid>
 *
 * Env:
 *   SWINGSCORE_API_URL  — default http://localhost:8080
 *   ADMIN_TOKEN         — sent as X-Admin-Token if set
 */

import { randomInt } from "node:crypto";

const apiBase = (process.env.SWINGSCORE_API_URL ?? "http://localhost:8080").replace(/\/$/, "");
const adminToken = process.env.ADMIN_TOKEN ?? "";

function headers() {
  const h = { Accept: "application/json", "Content-Type": "application/json" };
  if (adminToken) h["X-Admin-Token"] = adminToken;
  return h;
}

async function fetchJson(path, options = {}) {
  const res = await fetch(`${apiBase}${path}`, { ...options, headers: { ...headers(), ...options.headers } });
  const text = await res.text();
  let body;
  try {
    body = text ? JSON.parse(text) : {};
  } catch {
    body = { raw: text };
  }
  if (!res.ok) {
    const msg = body.error ?? body.message ?? res.statusText;
    throw new Error(`${res.status} ${path}: ${msg}`);
  }
  return body;
}

function shuffleInPlace(arr) {
  for (let i = arr.length - 1; i > 0; i--) {
    const j = randomInt(i + 1);
    [arr[i], arr[j]] = [arr[j], arr[i]];
  }
  return arr;
}

/**
 * Same rules as UI buildNumberSlotMap (PrelimScoringPage.tsx).
 */
function buildVotePool(heatSlots, divisionType, votesForPrelim) {
  const pool = [];
  for (const slot of heatSlots) {
    if (!slot.numbers?.length) continue;
    if (
      divisionType === "random_partner" &&
      votesForPrelim &&
      slot.scoring_role &&
      slot.scoring_role !== votesForPrelim
    ) {
      continue;
    }
    pool.push({
      heat_slot_id: slot.id,
      competitor_id: slot.competitor_id,
    });
  }
  return pool;
}

function scoreRow(judgeId, target, isYes, altRank) {
  const row = {
    judge_id: judgeId,
    heat_slot_id: target.heat_slot_id,
    is_yes: isYes,
  };
  if (target.competitor_id) row.competitor_id = target.competitor_id;
  if (!isYes && altRank != null) row.alt_rank = altRank;
  return row;
}

function buildBallotForJudge(judge, pool, yesCount, altCount, alternatesRanked, divisionType) {
  if (divisionType === "random_partner") {
    for (const t of pool) {
      if (!t.competitor_id) {
        throw new Error("random_partner heat_slots must include competitor_id on each scorable row");
      }
    }
  }

  const need = yesCount + altCount;
  if (pool.length < need) {
    throw new Error(
      `Judge ${judge.name} (${judge.id}): need ${need} distinct targets (yes=${yesCount}, alt=${altCount}) but pool size is ${pool.length}. Add competitors/heats or lower prelim counts.`
    );
  }

  const shuffled = shuffleInPlace([...pool]);
  const yesPicks = shuffled.slice(0, yesCount);
  const altPicks = shuffled.slice(yesCount, yesCount + altCount);

  const rows = [];
  for (const t of yesPicks) {
    rows.push(scoreRow(judge.id, t, true, undefined));
  }
  for (let i = 0; i < altPicks.length; i++) {
    const t = altPicks[i];
    rows.push(scoreRow(judge.id, t, false, alternatesRanked ? i + 1 : undefined));
  }
  return rows;
}

async function main() {
  const compId = process.argv[2];
  if (!compId?.match(/^[0-9a-f-]{36}$/i)) {
    console.error("Usage: node scripts/fill-random-prelim-scores.mjs <competition-uuid>");
    process.exit(1);
  }

  const [competition, prelim] = await Promise.all([
    fetchJson(`/api/competitions/${compId}`),
    fetchJson(`/api/competitions/${compId}/prelim`),
  ]);

  if (!prelim.has_config) {
    throw new Error("Prelim config not set for this competition.");
  }
  const judges = prelim.judges ?? [];
  if (!judges.length) {
    throw new Error("No judges assigned to prelim for this competition.");
  }
  const heatSlots = prelim.heat_slots ?? [];
  if (!heatSlots.length) {
    throw new Error("No prelim heat slots — generate heats first.");
  }

  const yesCount = prelim.config?.yes_count ?? 0;
  const altCount = prelim.config?.alternate_count ?? 0;
  const alternatesRanked = Boolean(prelim.config?.alternates_ranked);
  const divisionType = competition.division_type;

  const allRows = [];
  for (const judge of judges) {
    const vf = judge.votes_for_prelim === "follow" ? "follow" : "lead";
    const pool = buildVotePool(heatSlots, divisionType, vf);
    const ballot = buildBallotForJudge(judge, pool, yesCount, altCount, alternatesRanked, divisionType);
    allRows.push(...ballot);
  }

  await fetchJson(`/api/competitions/${compId}/prelim/scores`, {
    method: "PUT",
    body: JSON.stringify({ scores: allRows }),
  });

  console.log(
    `OK: wrote ${allRows.length} prelim score rows for competition ${compId} (${competition.name}, ${divisionType}).`
  );
}

main().catch((err) => {
  console.error(err.message || err);
  process.exit(1);
});
