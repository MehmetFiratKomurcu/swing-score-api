-- Tear down full schema (dev / reset only). Reverse dependency order.

DROP TABLE IF EXISTS final_scores;
DROP TABLE IF EXISTS advanced_to_final;
DROP TABLE IF EXISTS prelim_scores;
DROP TABLE IF EXISTS heat_slots;
DROP TABLE IF EXISTS heats;
DROP TABLE IF EXISTS prelim_config;
DROP TABLE IF EXISTS pairs;
DROP TABLE IF EXISTS competition_judges;
DROP TABLE IF EXISTS judges;
DROP TABLE IF EXISTS competitors;
DROP TABLE IF EXISTS competitions;
DROP TABLE IF EXISTS events;
DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS users;

DROP EXTENSION IF EXISTS citext;
