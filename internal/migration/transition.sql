WITH affected AS (
    SELECT record, jsonb_agg(change ORDER BY seq) AS changes
    FROM pg_temp.flow_changes GROUP BY record
), updated AS (
    UPDATE flow.records r SET version=r.version+1, updated=now()
    FROM affected a WHERE r.id=a.record
    RETURNING r.id, r.version, a.changes
), logged AS (
    INSERT INTO flow.history(record,version,actor,changes)
    SELECT id,version,current_user,jsonb_build_object('from',$1::bigint,'to',$2::bigint,'steps',changes)
    FROM updated RETURNING id,record,changes
), batch AS (
    UPDATE flow.stream SET cursor=cursor+(SELECT count(*) FROM logged)
    RETURNING cursor
)
INSERT INTO flow.outbox(operation,ordinal,event,payload,cursor)
SELECT id,1,'record.migrated',changes,cursor-count(*) OVER ()+row_number() OVER (ORDER BY record)
FROM logged CROSS JOIN batch
