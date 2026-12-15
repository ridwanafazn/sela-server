ALTER TABLE privacy_preferences DROP COLUMN profile_context_enabled;

ALTER TABLE profiles
    DROP CONSTRAINT profiles_gender_check,
    DROP COLUMN gender,
    DROP COLUMN birth_date,
    DROP COLUMN city;
