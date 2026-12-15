-- A machine has one approved registration per connector, and that row is the
-- token it connects with. A registration nobody has approved may wait beside
-- it: a printer that holds a token and registers again is given a new code for
-- an operator to decide, and a code that ran out stays here until a restart
-- removes it.
DROP INDEX device_registration_by_fingerprint;

CREATE UNIQUE INDEX device_registration_by_fingerprint
    ON device_registration (connector, fingerprint) WHERE approved;
