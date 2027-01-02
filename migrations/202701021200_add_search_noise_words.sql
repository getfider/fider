ALTER TABLE tenants ADD search_noise_words TEXT NOT NULL DEFAULT 'add, support, for, implement, create, make, allow, enable, provide, some, also, include, very, and, to, a, able, function, feature, app';

-- The migration program sets fider.search_noise_words from the old SEARCH_NOISE_WORDS setting. Without this setting, the sites keep the default words.
UPDATE tenants SET search_noise_words = replace(current_setting('fider.search_noise_words', true), '|', ', ')
WHERE trim(current_setting('fider.search_noise_words', true)) <> '';
