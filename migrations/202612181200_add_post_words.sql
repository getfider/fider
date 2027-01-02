-- "uses" is the number of visible posts that have the word. At 0, the row goes away.
CREATE TABLE post_words (
    tenant_id INT NOT NULL,
    word TEXT NOT NULL,
    plain TEXT NOT NULL,
    uses INT NOT NULL
);

-- One form for each word, thus 2 ways to write the same word find the same posts.
-- In each block, letter 1 of the first list becomes letter 1 of the second list, and so on. A letter without a partner goes away.
CREATE FUNCTION search_plain(word TEXT) RETURNS TEXT AS $$
    SELECT translate(translate(translate(translate(translate(lower(unaccent(normalize(word, NFKC))),
        -- Arabic and Persian letters
        'يىكأإآٱةؤئ',
        'ییکااااهوی'),
        -- Arabic and Persian digits
        '٠١٢٣٤٥٦٧٨٩۰۱۲۳۴۵۶۷۸۹',
        '01234567890123456789'),
        -- Arabic vowel marks and the line that makes a word longer
        U&'\064B\064C\064D\064E\064F\0650\0651\0652\0653\0654\0655\0670\0640',
        ''),
        -- Greek: the last letter of a word
        'ς',
        'σ'),
        -- Japanese: Katakana to Hiragana
        'ァアィイゥウェエォオカガキギクグケゲコゴサザシジスズセゼソゾタダチヂッツヅテデトドナニヌネノハバパヒビピフブプヘベペホボポマミムメモャヤュユョヨラリルレロヮワヰヱヲンヴヵヶ',
        'ぁあぃいぅうぇえぉおかがきぎくぐけげこごさざしじすずせぜそぞただちぢっつづてでとどなにぬねのはばぱひびぴふぶぷへべぺほぼぽまみむめもゃやゅゆょよらりるれろゎわゐゑをんゔゕゖ')
$$ LANGUAGE sql STABLE;

-- Status 6 is a deleted post. levenshtein_less_equal fails for words with more than 255 letters.
CREATE FUNCTION visible_post_words(p posts) RETURNS SETOF post_words AS $$
    SELECT p.tenant_id, w.word, search_plain(w.word), 1
    FROM unnest(tsvector_to_array(p.search)) AS w(word)
    WHERE p.is_approved AND p.status <> 6 AND length(w.word) <= 255
$$ LANGUAGE sql STABLE;

-- post_words must contain only the words of the visible posts (approved and not deleted). Thus, a deleted post leaves no words (for example an e-mail address).
-- A change that does not change the words of a visible post does nothing and gets no lock.
CREATE FUNCTION sync_post_words() RETURNS trigger SET search_path FROM CURRENT AS $$
DECLARE
    changes post_words[];
BEGIN
    IF TG_OP = 'INSERT' THEN
        changes := ARRAY(
            SELECT ROW(w.tenant_id, w.word, w.plain, COUNT(*))::post_words FROM new_posts p, visible_post_words(p) AS w
            GROUP BY w.tenant_id, w.word, w.plain
        );
    ELSIF TG_OP = 'DELETE' THEN
        changes := ARRAY(
            SELECT ROW(w.tenant_id, w.word, w.plain, -COUNT(*))::post_words FROM old_posts p, visible_post_words(p) AS w
            GROUP BY w.tenant_id, w.word, w.plain
        );
    ELSE
        changes := ARRAY(
            SELECT ROW(tenant_id, word, plain, SUM(n))::post_words FROM (
                SELECT w.*, 1 AS n FROM new_posts p, visible_post_words(p) AS w
                UNION ALL
                SELECT w.*, -1 FROM old_posts p, visible_post_words(p) AS w
            ) AS t
            GROUP BY tenant_id, word, plain
            HAVING SUM(n) <> 0
        );
    END IF;

    -- Only 1 writer for each tenant can change the words at the same time. The other writers wait until it commits.
    -- Without the lock, 2 writers that change the same words in a different sequence can wait for each other (deadlock).
    -- The sort gives the same sequence for the tenants too.
    PERFORM pg_advisory_xact_lock('post_words'::regclass::int, t.tenant_id)
    FROM (SELECT DISTINCT tenant_id FROM unnest(changes) ORDER BY 1) AS t;

    INSERT INTO post_words
    SELECT * FROM unnest(changes) WHERE uses > 0
    ON CONFLICT (tenant_id, word) DO UPDATE SET uses = post_words.uses + excluded.uses;

    -- New posts only add words. With old table statistics, these steps are very slow for thousands of new posts.
    IF TG_OP <> 'INSERT' THEN
        DELETE FROM post_words v
        USING unnest(changes) AS c
        WHERE v.tenant_id = c.tenant_id AND v.word = c.word AND v.uses + c.uses <= 0;

        UPDATE post_words v SET uses = v.uses + c.uses
        FROM unnest(changes) AS c
        WHERE v.tenant_id = c.tenant_id AND v.word = c.word AND c.uses < 0;
    END IF;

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
SELECT tenant_id, word, search_plain(word), uses FROM (
    SELECT p.tenant_id, w.word, COUNT(*) AS uses
    FROM posts p, unnest(tsvector_to_array(p.search)) AS w(word)
    WHERE p.is_approved AND p.status <> 6 AND length(w.word) <= 255
    GROUP BY p.tenant_id, w.word
) AS words;

ALTER TABLE post_words
    ADD PRIMARY KEY (tenant_id, word),
    ADD FOREIGN KEY (tenant_id) REFERENCES tenants(id);

CREATE INDEX post_words_plain_trgm ON post_words USING GIN (plain gin_trgm_ops);

-- Without this, the first searches are slow until Postgres collects the table statistics.
ANALYZE post_words;
