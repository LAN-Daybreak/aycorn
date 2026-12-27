CREATE TABLE workflow (
    id INTEGER PRIMARY KEY,
    name VARCHAR NOT NULL,
    description VARCHAR,
    timeCreated TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TRIGGER setWorkflowTimeModified
AFTER UPDATE ON workflow
FOR EACH ROW
WHEN NEW.timeModified IS OLD.timeModified
BEGIN
    UPDATE workflow SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;

CREATE TABLE stage (
    id INTEGER PRIMARY KEY,
    workflow INTEGER NOT NULL,
    name VARCHAR NOT NULL,
    description VARCHAR,
    color VARCHAR NOT NULL,
    icon VARCHAR NOT NULL,
    position INTEGER NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('open', 'todo', 'doing', 'done')),
    timeCreated TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),

    FOREIGN KEY (workflow) REFERENCES workflow(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX oneOpenStagePerWorkflow ON stage(workflow) WHERE type = 'open';

CREATE TRIGGER setStageTimeModified
AFTER UPDATE ON stage
FOR EACH ROW
WHEN NEW.timeModified IS OLD.timeModified
BEGIN
    UPDATE stage SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;

CREATE TRIGGER cascadeStageUpdateToWorkflow
AFTER UPDATE ON stage
FOR EACH ROW
BEGIN
    UPDATE workflow SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
      WHERE id = NEW.workflow;
END;

-- Added in migration 00008: folders for grouping projects on the projects page.
CREATE TABLE project_folder (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL DEFAULT '',
    isDefault    INTEGER NOT NULL DEFAULT 0 CHECK(isDefault IN (0, 1)),
    sortOrder    INTEGER NOT NULL DEFAULT 0,
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TRIGGER project_folder_timeModified
AFTER UPDATE ON project_folder
FOR EACH ROW
BEGIN
    UPDATE project_folder SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = OLD.id;
END;

CREATE TABLE project (
    id INTEGER PRIMARY KEY,
    name VARCHAR,
    workflow INTEGER,
    timeCreated TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    -- Added in migration 00008.
    folder INTEGER REFERENCES project_folder(id) ON DELETE RESTRICT,
    archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0, 1)),
    -- Added in migration 00010.
    icon TEXT NOT NULL DEFAULT 'folder',
    color TEXT NOT NULL DEFAULT 'gray',
    -- Added in migration 00016: JSON map of task ID -> reverse priority rank (0 = bottom, higher = top).
    taskOrder TEXT NOT NULL DEFAULT '{}',

    FOREIGN KEY (workflow) REFERENCES workflow(id)
);

-- Added in migration 00008: pin membership *and* pin order. Row existence ==
-- pinned; there is no `pinned` column on project. Pin order drives the sidebar.
CREATE TABLE pinned_project (
    project   INTEGER PRIMARY KEY REFERENCES project(id) ON DELETE CASCADE,
    sortIndex INTEGER NOT NULL
);

-- Narrowed in migration 00008: only a content change bumps timeModified, so
-- filing into a folder or archiving doesn't reshuffle the "last updated" sort.
CREATE TRIGGER setProjectTimeModified
AFTER UPDATE ON project
FOR EACH ROW
WHEN NEW.timeModified IS OLD.timeModified
 AND (NEW.name IS NOT OLD.name OR NEW.workflow IS NOT OLD.workflow)
BEGIN
    UPDATE project SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;

CREATE TABLE checklist (
    id INTEGER PRIMARY KEY,
    project INTEGER,
    name VARCHAR,
    description VARCHAR DEFAULT '',
    timeCreated TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    isDefault BOOLEAN,

    FOREIGN KEY (project) REFERENCES project(id)
);

CREATE INDEX idx_checklist_project ON checklist(project);

CREATE TRIGGER setChecklistTimeModified
AFTER UPDATE ON checklist
FOR EACH ROW
WHEN NEW.timeModified IS OLD.timeModified
BEGIN
    UPDATE checklist SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;

CREATE TRIGGER oneDefaultChecklistPerProject_Update
AFTER UPDATE OF isDefault ON checklist
WHEN NEW.isDefault = True
BEGIN
    UPDATE checklist
    SET isDefault = 0
    WHERE project = NEW.project
      AND id != NEW.id
      AND isDefault = 1;
END;

CREATE TRIGGER oneDefaultChecklistPerProject_Insert
AFTER INSERT ON checklist
WHEN NEW.isDefault = 1
BEGIN
    UPDATE checklist
    SET isDefault = 0
    WHERE project = NEW.project
      AND id != NEW.id
      AND isDefault = 1;
END;

-- Added in migration 00003: task types as a first-class table.
CREATE TABLE task_type_category (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL DEFAULT '',
    isDefault    INTEGER NOT NULL DEFAULT 0 CHECK(isDefault IN (0, 1)),
    sortOrder    INTEGER NOT NULL DEFAULT 0,
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TRIGGER task_type_category_timeModified
AFTER UPDATE ON task_type_category
FOR EACH ROW
BEGIN
    UPDATE task_type_category SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = OLD.id;
END;

CREATE TABLE task_type (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL,
    description  TEXT    NOT NULL DEFAULT '',
    icon         TEXT    NOT NULL DEFAULT 'square-check',
    color        TEXT    NOT NULL DEFAULT 'gray',
    isDefault    INTEGER NOT NULL DEFAULT 0 CHECK(isDefault IN (0, 1)),
    category     INTEGER REFERENCES task_type_category(id) ON DELETE RESTRICT,
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TRIGGER task_type_timeModified
AFTER UPDATE ON task_type
FOR EACH ROW
BEGIN
    UPDATE task_type SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = OLD.id;
END;

-- DEPRECATED. Task types used to be enabled per project; every type is now
-- available in every project, and no application code reads or writes this
-- table. It is kept only so the historical enablement data survives one more
-- release, and will be dropped by a future migration.
CREATE TABLE project_task_type (
    project   INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    task_type INTEGER NOT NULL REFERENCES task_type(id) ON DELETE CASCADE,
    PRIMARY KEY (project, task_type)
);

CREATE TABLE task (
    id                  INTEGER PRIMARY KEY,
    checklist           INTEGER,
    stage               INTEGER NOT NULL,
    type                INTEGER NOT NULL REFERENCES task_type(id),
    name                VARCHAR DEFAULT '',
    body                TEXT    DEFAULT '[]',
    timeCreated         TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified        TIMESTAMP DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timePlannedStart    TIMESTAMP DEFAULT NULL,
    timePlannedEnd      TIMESTAMP DEFAULT NULL,
    hasTimePlannedStart BOOLEAN NOT NULL DEFAULT 0,
    hasTimePlannedEnd   BOOLEAN NOT NULL DEFAULT 0,
    timeCompleted       TIMESTAMP DEFAULT NULL,
    priority            TEXT CHECK(priority IN ('Urgent','High','Medium','Low')),

    FOREIGN KEY (checklist) REFERENCES checklist(id),
    FOREIGN KEY (stage)     REFERENCES stage(id) ON DELETE RESTRICT
);

CREATE INDEX idx_task_checklist_stage ON task(checklist, stage);
CREATE INDEX idx_task_planned_order ON task(timePlannedStart, timePlannedEnd, timeCreated DESC, id);

-- Added in migration 00014: multi-assignee join table.
CREATE TABLE task_assignee (
    task     INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    name     TEXT    NOT NULL COLLATE NOCASE,
    position INTEGER NOT NULL,
    PRIMARY KEY (task, name)
);

CREATE INDEX idx_task_assignee_name ON task_assignee(name);

CREATE TRIGGER touchTaskOnAssigneeInsert
AFTER INSERT ON task_assignee
FOR EACH ROW
BEGIN
    UPDATE task SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
     WHERE id = NEW.task;
END;

CREATE TRIGGER touchTaskOnAssigneeDelete
AFTER DELETE ON task_assignee
FOR EACH ROW
BEGIN
    UPDATE task SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
     WHERE id = OLD.task;
END;

CREATE TRIGGER setTaskTimeModified
AFTER UPDATE ON task
FOR EACH ROW
WHEN NEW.timeModified IS OLD.timeModified
BEGIN
    UPDATE task SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;

CREATE TRIGGER cascadeTaskUpdateToParents
AFTER UPDATE ON task
FOR EACH ROW
BEGIN
    UPDATE checklist SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
      WHERE id = NEW.checklist;
    UPDATE project SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
      WHERE id = (SELECT project FROM checklist WHERE id = NEW.checklist);
END;

CREATE TRIGGER cascadeChecklistUpdateToProject
AFTER UPDATE ON checklist
FOR EACH ROW
BEGIN
    UPDATE project SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
      WHERE id = NEW.project;
END;

CREATE TRIGGER checkTimePlannedEnd_Insert
BEFORE INSERT ON task
WHEN NEW.timePlannedEnd IS NOT NULL
   AND (NEW.timePlannedStart IS NULL OR NEW.timePlannedEnd < NEW.timePlannedStart)
BEGIN
    SELECT RAISE(ABORT, 'timePlannedEnd cannot be set without timePlannedStart, and must be on or after it');
END;

CREATE TRIGGER checkTimePlannedEnd_Update
BEFORE UPDATE ON task
WHEN NEW.timePlannedEnd IS NOT NULL
   AND (NEW.timePlannedStart IS NULL OR NEW.timePlannedEnd < NEW.timePlannedStart)
BEGIN
    SELECT RAISE(ABORT, 'timePlannedEnd cannot be set without timePlannedStart, and must be on or after it');
END;

CREATE TRIGGER setTaskTimeCompletedOnDoneStage_Insert
AFTER INSERT ON task
FOR EACH ROW
WHEN NEW.timeCompleted IS NULL
   AND (SELECT type FROM stage WHERE id = NEW.stage) = 'done'
BEGIN
    UPDATE task SET timeCompleted = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;

CREATE TRIGGER setTaskTimeCompletedOnDoneStage_Update
AFTER UPDATE OF stage ON task
FOR EACH ROW
WHEN NEW.stage IS NOT OLD.stage
BEGIN
    UPDATE task
    SET timeCompleted = CASE
        WHEN (SELECT type FROM stage WHERE id = NEW.stage) = 'done' AND NEW.timeCompleted IS NULL
            THEN strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
        WHEN (SELECT type FROM stage WHERE id = NEW.stage) != 'done'
            THEN NULL
        ELSE NEW.timeCompleted
    END
    WHERE id = NEW.id;
END;

CREATE TABLE task_relationship_type (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    fromName     TEXT    NOT NULL,
    toName       TEXT    NOT NULL,
    behavior     TEXT    NOT NULL CHECK(behavior IN ('blocking', 'subtask', 'link')),
    icon         TEXT    NOT NULL DEFAULT 'link',
    color        TEXT    NOT NULL DEFAULT 'gray',
    isSystem     INTEGER NOT NULL DEFAULT 0 CHECK(isSystem IN (0, 1)),
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TRIGGER task_relationship_type_timeModified
AFTER UPDATE ON task_relationship_type
FOR EACH ROW
BEGIN
    UPDATE task_relationship_type SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = OLD.id;
END;

CREATE TABLE task_relationship (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    fromTask         INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    toTask           INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    relationshipType INTEGER NOT NULL REFERENCES task_relationship_type(id) ON DELETE RESTRICT,
    timeCreated      TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified     TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    CHECK (fromTask <> toTask),
    UNIQUE (fromTask, toTask, relationshipType)
);

CREATE TRIGGER task_relationship_timeModified
AFTER UPDATE ON task_relationship
FOR EACH ROW
BEGIN
    UPDATE task_relationship SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = OLD.id;
END;

-- Added in migration 00011: email+password auth, hashed sessions, login attempt tracking.
CREATE TABLE user (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    name          TEXT    NOT NULL,
    password_hash TEXT    NOT NULL,
    theme         TEXT    NOT NULL DEFAULT 'default',
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE session (
    token_hash   TEXT    PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
);

CREATE INDEX idx_session_user_id ON session(user_id);
CREATE INDEX idx_session_expires_at ON session(expires_at);

CREATE TABLE login_attempt (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    at      INTEGER NOT NULL,
    ip      TEXT    NOT NULL,
    account TEXT    NOT NULL,
    user_id INTEGER REFERENCES user(id) ON DELETE SET NULL,
    success INTEGER NOT NULL DEFAULT 0 CHECK(success IN (0, 1)),
    reason  TEXT    NOT NULL
);

CREATE INDEX idx_login_attempt_ip_at ON login_attempt(ip, at);
CREATE INDEX idx_login_attempt_account_at ON login_attempt(account, at);
CREATE INDEX idx_login_attempt_at ON login_attempt(at);

-- Added in migration 00013: MCP Personal Access Tokens & OAuth 2.1 authorization server.
CREATE TABLE api_token (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    token_prefix TEXT    NOT NULL,
    token_hash   TEXT    NOT NULL UNIQUE,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER,
    expires_at   INTEGER
);

CREATE INDEX idx_api_token_user_id ON api_token(user_id);

CREATE TABLE oauth_client (
    client_id                  TEXT    PRIMARY KEY,
    client_name                TEXT    NOT NULL,
    redirect_uris              TEXT    NOT NULL,
    token_endpoint_auth_method TEXT    NOT NULL DEFAULT 'none',
    created_at                 INTEGER NOT NULL,
    last_used_at               INTEGER
);

CREATE TABLE oauth_auth_code (
    code_hash             TEXT    PRIMARY KEY,
    family_id             TEXT    NOT NULL DEFAULT '',
    client_id             TEXT    NOT NULL REFERENCES oauth_client(client_id) ON DELETE CASCADE,
    user_id               INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    redirect_uri          TEXT    NOT NULL,
    code_challenge        TEXT    NOT NULL,
    code_challenge_method TEXT    NOT NULL DEFAULT 'S256',
    scope                 TEXT    NOT NULL DEFAULT '',
    resource              TEXT    NOT NULL DEFAULT '',
    created_at            INTEGER NOT NULL,
    expires_at            INTEGER NOT NULL,
    used_at               INTEGER
);

CREATE INDEX idx_oauth_auth_code_expires_at ON oauth_auth_code(expires_at);

CREATE TABLE oauth_token (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    family_id          TEXT    NOT NULL,
    client_id          TEXT    NOT NULL REFERENCES oauth_client(client_id) ON DELETE CASCADE,
    user_id            INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    access_token_hash  TEXT    NOT NULL UNIQUE,
    refresh_token_hash TEXT    NOT NULL UNIQUE,
    scope              TEXT    NOT NULL DEFAULT '',
    resource           TEXT    NOT NULL DEFAULT '',
    created_at         INTEGER NOT NULL,
    last_used_at       INTEGER,
    access_expires_at  INTEGER NOT NULL,
    refresh_expires_at INTEGER NOT NULL,
    rotated_at         INTEGER,
    revoked_at         INTEGER
);

CREATE INDEX idx_oauth_token_user_id ON oauth_token(user_id);
CREATE INDEX idx_oauth_token_client_id ON oauth_token(client_id);
CREATE INDEX idx_oauth_token_family_id ON oauth_token(family_id);

-- Added in migration 00015: task description image attachments.
CREATE TABLE attachment (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    task        INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    mime        TEXT    NOT NULL,
    size        INTEGER NOT NULL,
    data        BLOB    NOT NULL,
    timeCreated TEXT    NOT NULL
);

CREATE INDEX idx_attachment_task ON attachment(task);

-- Added in migration 00017: project documents, tags, and document image attachments.
CREATE TABLE document (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    project      INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    title        TEXT    NOT NULL,
    kind         TEXT    NOT NULL DEFAULT 'markdown' CHECK (kind IN ('markdown', 'pdf')),
    body         TEXT    NOT NULL DEFAULT '[]',
    markdown     TEXT    NOT NULL DEFAULT '',
    fileName     TEXT    NOT NULL DEFAULT '',
    mime         TEXT    NOT NULL DEFAULT 'text/markdown',
    fileSize     INTEGER NOT NULL DEFAULT 0,
    fileData     BLOB,
    isOutdated   INTEGER NOT NULL DEFAULT 0 CHECK (isOutdated IN (0, 1)),
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX idx_document_project ON document(project);
CREATE INDEX idx_document_project_outdated ON document(project, isOutdated);

CREATE TRIGGER setDocumentTimeModified
AFTER UPDATE ON document
FOR EACH ROW
WHEN NEW.timeModified IS OLD.timeModified
BEGIN
    UPDATE document SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;

CREATE TABLE document_tag (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    project INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name    TEXT    NOT NULL,
    color   TEXT    NOT NULL DEFAULT 'gray',
    UNIQUE(project, name COLLATE NOCASE)
);

CREATE TABLE document_tag_assignment (
    document INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    tag      INTEGER NOT NULL REFERENCES document_tag(id) ON DELETE CASCADE,
    PRIMARY KEY (document, tag)
);

CREATE INDEX idx_document_tag_assignment_tag ON document_tag_assignment(tag);

CREATE TABLE document_attachment (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    document    INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    mime        TEXT    NOT NULL,
    size        INTEGER NOT NULL,
    data        BLOB    NOT NULL,
    timeCreated TEXT    NOT NULL
);

CREATE INDEX idx_document_attachment_document ON document_attachment(document);

-- Added in migration 00018: links between tasks and project documents.
CREATE TABLE task_document (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    task        INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    document    INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    timeCreated TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(task, document)
);

CREATE INDEX idx_task_document_task ON task_document(task);
CREATE INDEX idx_task_document_document ON task_document(document);

-- Added in migration 00019: full-text search index over project documents.
CREATE VIRTUAL TABLE document_fts USING fts5(
    title,
    fileName,
    markdown,
    content='document',
    content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);

CREATE TRIGGER document_fts_ai AFTER INSERT ON document BEGIN
    INSERT INTO document_fts(rowid, title, fileName, markdown)
    VALUES (new.id, new.title, new.fileName, new.markdown);
END;

CREATE TRIGGER document_fts_ad AFTER DELETE ON document BEGIN
    INSERT INTO document_fts(document_fts, rowid, title, fileName, markdown)
    VALUES ('delete', old.id, old.title, old.fileName, old.markdown);
END;

CREATE TRIGGER document_fts_au AFTER UPDATE OF title, fileName, markdown ON document BEGIN
    INSERT INTO document_fts(document_fts, rowid, title, fileName, markdown)
    VALUES ('delete', old.id, old.title, old.fileName, old.markdown);
    INSERT INTO document_fts(rowid, title, fileName, markdown)
    VALUES (new.id, new.title, new.fileName, new.markdown);
END;

-- Added in migration 00020: directed knowledge-graph links between project documents.
CREATE TABLE document_link (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    fromDocument INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    toDocument   INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    linkType     TEXT    NOT NULL DEFAULT 'relates_to'
                 CHECK (linkType IN ('sequence', 'parent_child', 'references', 'relates_to')),
    label        TEXT    NOT NULL DEFAULT '',
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(fromDocument, toDocument, linkType),
    CHECK(fromDocument <> toDocument)
);

CREATE INDEX idx_document_link_from ON document_link(fromDocument);
CREATE INDEX idx_document_link_to ON document_link(toDocument);
-- Sequences are strict doubly-linked chains: one next and one previous per document.
CREATE UNIQUE INDEX idx_document_link_sequence_from ON document_link(fromDocument) WHERE linkType = 'sequence';
CREATE UNIQUE INDEX idx_document_link_sequence_to ON document_link(toDocument) WHERE linkType = 'sequence';
