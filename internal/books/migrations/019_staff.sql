-- People who do not keep the books hand in what they paid and where they drove, and see only that.
-- giver is who handed a paper in, asked since when they are asked for what only they know about it, sub who a
-- colleague's contact is when they sign in.
ALTER TABLE expense ADD COLUMN giver TEXT NOT NULL DEFAULT '';
ALTER TABLE expense ADD COLUMN asked TEXT NOT NULL DEFAULT '';
CREATE INDEX expense_giver ON expense(giver) WHERE giver<>'';
ALTER TABLE partner ADD COLUMN sub TEXT NOT NULL DEFAULT '';
CREATE INDEX partner_sub ON partner(sub) WHERE sub<>'';

-- Whoever worked here so far was let in to keep the books, and goes on doing so.
INSERT INTO setting (name, value) SELECT 'keepers', json_group_array(sub) FROM (SELECT sub FROM kit_person WHERE seen_at<>'' AND active=1 AND admin=0 ORDER BY sub) HAVING count(*)>0;
UPDATE partner SET sub=coalesce((SELECT max(k.sub) FROM kit_person k WHERE k.active=1 AND (k.email<>'' AND k.email=partner.party->>'$.email' COLLATE NOCASE OR k.name=partner.name COLLATE NOCASE) HAVING count(*)=1),'')
  WHERE staff=1 AND gone=0 AND (SELECT count(*) FROM partner x WHERE x.staff=1 AND x.gone=0 AND x.name=partner.name COLLATE NOCASE)=1;
