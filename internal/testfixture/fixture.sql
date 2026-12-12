CREATE TABLE metadata(snapshot TEXT NOT NULL, format TEXT NOT NULL);
CREATE TABLE taxa(
 taxid INTEGER PRIMARY KEY, name TEXT NOT NULL, rank TEXT NOT NULL,
 parent INTEGER REFERENCES taxa(taxid), depth INTEGER NOT NULL, child_count INTEGER NOT NULL
);
CREATE INDEX children ON taxa(parent,taxid);
CREATE TABLE merged(old_id INTEGER PRIMARY KEY, current_id INTEGER REFERENCES taxa(taxid));
CREATE TABLE deleted(taxid INTEGER PRIMARY KEY);

-- Deliberately abbreviated hierarchy. All relationships and counts are fixture-only.
INSERT INTO taxa VALUES
 (1,'root','no rank',NULL,0,1),
 (9605,'Homo','genus',1,1,1),
 (9606,'Homo sapiens','species',9605,2,0);
INSERT INTO merged VALUES (101,9606);
INSERT INTO deleted VALUES (102);
