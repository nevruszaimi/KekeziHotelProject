-- Existing installations only. Run once during maintenance after backing up.
-- Match complete old schedules only. Custom schedules are left for host review.
BEGIN;
DO $$ BEGIN
    PERFORM id FROM rooms ORDER BY id FOR UPDATE;
END $$;
WITH schedules(slug, previous, revised) AS (VALUES
    ('standard-double-room', ARRAY[50,60]::numeric[], ARRAY[60,60]::numeric[]),
    ('economy-twin-room', ARRAY[45,55]::numeric[], ARRAY[55,55]::numeric[]),
    ('superior-triple-room-1', ARRAY[50,60,75]::numeric[], ARRAY[60,60,70]::numeric[]),
    ('superior-triple-room-2', ARRAY[50,60,75]::numeric[], ARRAY[60,60,70]::numeric[]),
    ('triple-room-city-view', ARRAY[50,60,75]::numeric[], ARRAY[60,60,70]::numeric[]),
    ('family-suite', ARRAY[60,65,75,90,105]::numeric[], ARRAY[75,75,75,105,125]::numeric[])
), eligible AS (
    SELECT r.id, s.revised FROM rooms r JOIN schedules s USING (slug)
    WHERE r.capacity = cardinality(s.previous)
      AND r.nightly_rate IN (s.previous[1],s.revised[1])
      AND (SELECT array_agg(o.guests::bigint ORDER BY o.guests) FROM room_occupancy_rates o WHERE o.room_id=r.id)
          = ARRAY(SELECT generate_series(1,r.capacity))::bigint[]
      AND (SELECT array_agg(o.nightly_rate ORDER BY o.guests) FROM room_occupancy_rates o WHERE o.room_id=r.id)
          = s.previous
), updated AS (
    UPDATE room_occupancy_rates o SET nightly_rate=e.revised[o.guests]
    FROM eligible e WHERE o.room_id=e.id RETURNING o.room_id
)
UPDATE rooms r SET nightly_rate=e.revised[1] FROM eligible e
WHERE r.id=e.id AND r.id IN (SELECT room_id FROM updated) RETURNING r.slug;
COMMIT;
