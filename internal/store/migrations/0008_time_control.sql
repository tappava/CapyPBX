-- Time control: holiday regions for schedules and time rules that send calls
-- for inbound routes, groups and chains elsewhere depending on a schedule.

ALTER TABLE schedules ADD COLUMN holiday_region TEXT NOT NULL DEFAULT '';

CREATE TABLE time_rules (
    id           INTEGER PRIMARY KEY,
    owner_type   TEXT NOT NULL,              -- route, group, chain
    owner_id     INTEGER NOT NULL,
    position     INTEGER NOT NULL DEFAULT 0, -- first matching rule wins
    schedule_id  INTEGER NOT NULL REFERENCES schedules(id) ON DELETE CASCADE,
    active_when  TEXT NOT NULL DEFAULT 'closed', -- closed or open
    target_type  TEXT NOT NULL,
    target       TEXT NOT NULL,
    note         TEXT NOT NULL DEFAULT '',
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME NOT NULL
);
CREATE INDEX time_rules_owner ON time_rules(owner_type, owner_id, position);

-- Rules disappear with their owner.
CREATE TRIGGER time_rules_route_deleted AFTER DELETE ON inbound_routes
BEGIN DELETE FROM time_rules WHERE owner_type = 'route' AND owner_id = OLD.id; END;
CREATE TRIGGER time_rules_group_deleted AFTER DELETE ON groups
BEGIN DELETE FROM time_rules WHERE owner_type = 'group' AND owner_id = OLD.id; END;
CREATE TRIGGER time_rules_chain_deleted AFTER DELETE ON chains
BEGIN DELETE FROM time_rules WHERE owner_type = 'chain' AND owner_id = OLD.id; END;
