-- Support post-level privacy, strict anonymous posting/commenting, and internal staff-only notes
ALTER TABLE posts
    ADD COLUMN is_private BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN is_anonymous BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX idx_posts_tenant_is_private ON posts (tenant_id, is_private);

ALTER TABLE comments
    ADD COLUMN is_internal BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN is_anonymous BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX idx_comments_post_is_internal ON comments (post_id, is_internal);

ALTER TABLE notifications
    ADD COLUMN is_anonymous BOOLEAN NOT NULL DEFAULT FALSE;
