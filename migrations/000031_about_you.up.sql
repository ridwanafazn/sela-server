-- What a person may tell about themselves so answers fit them better. All
-- optional. Reading it in AI features is a separate switch, off by default.
ALTER TABLE profiles
    ADD COLUMN gender varchar(20),
    ADD COLUMN birth_date date,
    ADD COLUMN city varchar(80),
    ADD CONSTRAINT profiles_gender_check CHECK (gender IN ('female', 'male'));

ALTER TABLE privacy_preferences
    ADD COLUMN profile_context_enabled boolean NOT NULL DEFAULT false;
