-- The next due job of one kind, however many of another kind wait before it (jobs.start).
CREATE INDEX kit_job_next ON kit_job(kind, run_at) WHERE state = 'waiting';
