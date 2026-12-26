-- First time a post or comment was approved. Edits can send approved content back to
-- moderation, and re-approving it must not repeat the "new post/comment" notifications.
ALTER TABLE posts ADD COLUMN IF NOT EXISTS approved_at TIMESTAMPTZ NULL;
ALTER TABLE comments ADD COLUMN IF NOT EXISTS approved_at TIMESTAMPTZ NULL;

UPDATE posts SET approved_at = created_at WHERE is_approved = true AND approved_at IS NULL;
UPDATE comments SET approved_at = created_at WHERE is_approved = true AND approved_at IS NULL;
