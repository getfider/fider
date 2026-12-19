CREATE TABLE post_words (
    tenant_id INT NOT NULL REFERENCES tenants(id),
    word TEXT NOT NULL,
    plain TEXT NOT NULL,
    PRIMARY KEY (tenant_id, word)
);

-- Status 6 is a deleted post. levenshtein_less_equal fails for words with more than 255 letters.
CREATE FUNCTION visible_post_words(p posts) RETURNS SETOF post_words AS $$
    SELECT p.tenant_id, w.word, lower(unaccent(w.word))
    FROM unnest(tsvector_to_array(p.search)) AS w(word)
    WHERE p.is_approved AND p.status <> 6 AND length(w.word) <= 255
$$ LANGUAGE sql STABLE;

-- post_words must contain only the words of the visible posts (approved and not deleted). Thus, a deleted post leaves no words (for example an e-mail address).
-- A change that does not change the words of a visible post does nothing and gets no lock.
CREATE FUNCTION sync_post_words() RETURNS trigger AS $$
DECLARE
    added post_words[];
    removed post_words[];
BEGIN
    IF TG_OP = 'INSERT' THEN
        added := ARRAY(SELECT DISTINCT w FROM new_posts p, visible_post_words(p) AS w);
    ELSIF TG_OP = 'DELETE' THEN
        removed := ARRAY(SELECT DISTINCT w FROM old_posts p, visible_post_words(p) AS w);
    ELSE
        added := ARRAY(
            SELECT w FROM new_posts p, visible_post_words(p) AS w
            EXCEPT
            SELECT w FROM old_posts p, visible_post_words(p) AS w
        );
        removed := ARRAY(
            SELECT w FROM old_posts p, visible_post_words(p) AS w
            EXCEPT
            SELECT w FROM new_posts p, visible_post_words(p) AS w
        );
    END IF;

    -- Only 1 writer for each tenant can change the words at the same time. The other writers wait until it commits.
    -- Without the lock, a writer can remove a word that a new post of a different writer has.
    -- The lock must be a separate statement. Only then, the next statements see the posts of the writers before.
    -- The sort gives all writers the same lock sequence, thus 2 writers cannot wait for each other (deadlock).
    PERFORM pg_advisory_xact_lock('post_words'::regclass::int, t.tenant_id)
    FROM (SELECT DISTINCT tenant_id FROM unnest(added || removed) ORDER BY 1) AS t;

    INSERT INTO post_words
    SELECT * FROM unnest(added)
    ON CONFLICT DO NOTHING;

    -- The quotes make the text search read the word as one word, as searchTerm in post.go does.
    DELETE FROM post_words v
    USING unnest(removed) AS r
    WHERE v.tenant_id = r.tenant_id AND v.word = r.word AND NOT EXISTS (
        SELECT FROM posts p
        WHERE p.tenant_id = r.tenant_id AND p.is_approved AND p.status <> 6
            AND p.search @@ ('''' || replace(replace(r.word, '\', '\\'), '''', '''''') || '''')::tsquery
    );

    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER posts_sync_words_insert
AFTER INSERT ON posts
REFERENCING NEW TABLE AS new_posts
FOR EACH STATEMENT EXECUTE FUNCTION sync_post_words();

CREATE TRIGGER posts_sync_words_update
AFTER UPDATE ON posts
REFERENCING OLD TABLE AS old_posts NEW TABLE AS new_posts
FOR EACH STATEMENT EXECUTE FUNCTION sync_post_words();

CREATE TRIGGER posts_sync_words_delete
AFTER DELETE ON posts
REFERENCING OLD TABLE AS old_posts
FOR EACH STATEMENT EXECUTE FUNCTION sync_post_words();

INSERT INTO post_words
SELECT DISTINCT w.* FROM posts p, visible_post_words(p) AS w;

CREATE INDEX post_words_plain_trgm ON post_words USING GIN (plain gin_trgm_ops);

-- Without this, the first searches are slow until Postgres collects the table statistics.
ANALYZE post_words;
