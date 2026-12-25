CREATE TABLE concepts (id TEXT PRIMARY KEY, data TEXT NOT NULL CHECK(json_valid(data)));
CREATE TABLE sessions (id TEXT PRIMARY KEY, data TEXT NOT NULL CHECK(json_valid(data)));
CREATE INDEX session_source ON sessions(json_extract(data,'$.source.provider'), json_extract(data,'$.source.session_id'));
CREATE TABLE session_concepts (
 session_id TEXT REFERENCES sessions(id),
 concept_id TEXT REFERENCES concepts(id),
 PRIMARY KEY(session_id, concept_id)
);
CREATE INDEX backlinks ON session_concepts(concept_id,session_id);
CREATE TABLE concept_parents (
 child TEXT REFERENCES concepts(id),
 parent TEXT REFERENCES concepts(id) DEFERRABLE INITIALLY DEFERRED,
 PRIMARY KEY(child,parent), CHECK(child <> parent)
);
CREATE VIRTUAL TABLE search USING fts5(content, tokenize='trigram');
PRAGMA user_version=1;
