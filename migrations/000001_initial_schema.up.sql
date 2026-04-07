-- Swing Score: full schema (fresh installs).
-- Apply: psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/000001_initial_schema.up.sql
-- Requires PostgreSQL 13+ (built-in gen_random_uuid).

-- ---------------------------------------------------------------------------
-- Extensions
-- ---------------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS citext;

-- ---------------------------------------------------------------------------
-- Auth
-- ---------------------------------------------------------------------------
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email CITEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE password_reset_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_password_reset_tokens_token_hash ON password_reset_tokens(token_hash);

-- ---------------------------------------------------------------------------
-- Events & competitions
-- ---------------------------------------------------------------------------
CREATE TABLE events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    year INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT events_name_year_unique UNIQUE (name, year)
);
CREATE INDEX idx_events_user_id ON events(user_id);

CREATE TABLE competitions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    division_type TEXT NOT NULL CHECK (division_type IN ('random_partner', 'fixed_partner', 'solo')),
    number_assignment_mode TEXT NOT NULL DEFAULT 'auto' CHECK (number_assignment_mode IN ('manual', 'auto')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_competitions_event_id ON competitions(event_id);

CREATE TABLE competitors (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    competition_id UUID NOT NULL REFERENCES competitions(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('lead', 'follow', 'solo')),
    email TEXT,
    number INT,
    partner_name TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_competitors_competition_id ON competitors(competition_id);
CREATE UNIQUE INDEX idx_competitors_competition_number_unique ON competitors(competition_id, number) WHERE number IS NOT NULL;

-- ---------------------------------------------------------------------------
-- Judges (scoped to event)
-- ---------------------------------------------------------------------------
CREATE TABLE judges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    email TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_judges_event_id ON judges(event_id);

-- Assignment per competition, round, and votes_for (mix & match: lead vs follow).
CREATE TABLE competition_judges (
    competition_id UUID NOT NULL REFERENCES competitions(id) ON DELETE CASCADE,
    judge_id UUID NOT NULL REFERENCES judges(id) ON DELETE CASCADE,
    votes_for TEXT NOT NULL DEFAULT 'lead' CHECK (votes_for IN ('lead', 'follow')),
    round TEXT NOT NULL CHECK (round IN ('prelim', 'final')),
    PRIMARY KEY (competition_id, judge_id, round)
);

-- ---------------------------------------------------------------------------
-- Pairs, heats, prelims
-- ---------------------------------------------------------------------------
CREATE TABLE pairs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    competition_id UUID NOT NULL REFERENCES competitions(id) ON DELETE CASCADE,
    lead_competitor_id UUID NOT NULL REFERENCES competitors(id) ON DELETE CASCADE,
    follow_competitor_id UUID NOT NULL REFERENCES competitors(id) ON DELETE CASCADE,
    round TEXT NOT NULL CHECK (round IN ('prelim', 'final')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_pairs_competition_round ON pairs(competition_id, round);

CREATE TABLE prelim_config (
    competition_id UUID PRIMARY KEY REFERENCES competitions(id) ON DELETE CASCADE,
    heat_count INT NOT NULL,
    yes_count INT NOT NULL,
    alternate_count INT NOT NULL,
    alternates_ranked BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE heats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    competition_id UUID NOT NULL REFERENCES competitions(id) ON DELETE CASCADE,
    round TEXT NOT NULL CHECK (round IN ('prelim', 'final')),
    heat_number INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT heats_competition_round_number_unique UNIQUE (competition_id, round, heat_number)
);
CREATE INDEX idx_heats_competition_round ON heats(competition_id, round);

CREATE TABLE heat_slots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    heat_id UUID NOT NULL REFERENCES heats(id) ON DELETE CASCADE,
    slot_order INT NOT NULL,
    competitor_id UUID REFERENCES competitors(id) ON DELETE CASCADE,
    pair_id UUID REFERENCES pairs(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT heat_slots_slot_check CHECK (
        (competitor_id IS NOT NULL AND pair_id IS NULL) OR
        (competitor_id IS NULL AND pair_id IS NOT NULL)
    )
);
CREATE INDEX idx_heat_slots_heat_id ON heat_slots(heat_id);

-- Mix & match: optional competitor_id (vote per lead/follow). Otherwise one row per slot.
CREATE TABLE prelim_scores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    judge_id UUID NOT NULL REFERENCES judges(id) ON DELETE CASCADE,
    heat_slot_id UUID NOT NULL REFERENCES heat_slots(id) ON DELETE CASCADE,
    competitor_id UUID REFERENCES competitors(id) ON DELETE CASCADE,
    is_yes BOOLEAN NOT NULL,
    alt_rank INT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_prelim_scores_judge_slot_competitor
    ON prelim_scores (judge_id, heat_slot_id, competitor_id) WHERE competitor_id IS NOT NULL;
CREATE UNIQUE INDEX idx_prelim_scores_judge_slot_no_competitor
    ON prelim_scores (judge_id, heat_slot_id) WHERE competitor_id IS NULL;
CREATE INDEX idx_prelim_scores_judge_id ON prelim_scores(judge_id);
CREATE INDEX idx_prelim_scores_heat_slot_id ON prelim_scores(heat_slot_id);

-- ---------------------------------------------------------------------------
-- Finals
-- ---------------------------------------------------------------------------
CREATE TABLE advanced_to_final (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    competition_id UUID NOT NULL REFERENCES competitions(id) ON DELETE CASCADE,
    competitor_id UUID REFERENCES competitors(id) ON DELETE CASCADE,
    pair_id UUID REFERENCES pairs(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT advanced_to_final_slot_check CHECK (
        (competitor_id IS NOT NULL AND pair_id IS NULL) OR
        (competitor_id IS NULL AND pair_id IS NOT NULL)
    )
);
CREATE UNIQUE INDEX idx_advanced_to_final_competitor ON advanced_to_final(competition_id, competitor_id) WHERE competitor_id IS NOT NULL;
CREATE UNIQUE INDEX idx_advanced_to_final_pair ON advanced_to_final(competition_id, pair_id) WHERE pair_id IS NOT NULL;

CREATE TABLE final_scores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    judge_id UUID NOT NULL REFERENCES judges(id) ON DELETE CASCADE,
    rank INT NOT NULL,
    competitor_id UUID REFERENCES competitors(id) ON DELETE CASCADE,
    pair_id UUID REFERENCES pairs(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT final_scores_slot_check CHECK (
        (competitor_id IS NOT NULL AND pair_id IS NULL) OR
        (competitor_id IS NULL AND pair_id IS NOT NULL)
    )
);
CREATE UNIQUE INDEX idx_final_scores_judge_competitor ON final_scores(judge_id, competitor_id) WHERE competitor_id IS NOT NULL;
CREATE UNIQUE INDEX idx_final_scores_judge_pair ON final_scores(judge_id, pair_id) WHERE pair_id IS NOT NULL;
CREATE INDEX idx_final_scores_judge_id ON final_scores(judge_id);
