ALTER TABLE wegrow_submissions ADD COLUMN IF NOT EXISTS activity_date date;
UPDATE wegrow_submissions SET activity_date = (submitted_at AT TIME ZONE 'Asia/Jakarta')::date WHERE activity_date IS NULL;
ALTER TABLE wegrow_submissions ALTER COLUMN activity_date SET NOT NULL;
ALTER TABLE wegrow_submissions ALTER COLUMN activity_date SET DEFAULT ((now() AT TIME ZONE 'Asia/Jakarta')::date);
