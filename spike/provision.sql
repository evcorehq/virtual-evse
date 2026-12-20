-- SPDX-License-Identifier: MIT
--
-- Registers the spike station in CitrineOS before it connects, as an
-- operator does. Station cp001 (the id in CitrineOS's EVerest start.sh) has
-- two EVSEs with one connector each, like the EVerest SIL config. Tenant 1
-- is CitrineOS's default tenant.
--
-- Without this, CitrineOS 1.8.4 (seen 2026-12-02):
-- - lost the first BootNotification ("No ChargingStation found with
--   stationId=cp001"), and in 1.6 never created the station, so it answered
--   StartTransaction with Invalid;
-- - failed StatusNotification (1.6) and TransactionEvent (2.0.1) with
--   "notNull Violation: Connector.evseId / Connector.connectorId", because
--   it cannot create a connector row it does not know.
--
-- Schema of CitrineOS v2.1.0: "ChargingStations".id is a serial key and the
-- OCPP station id is "ocppConnectionName"; the other tables refer to the
-- station by that serial key.
\set ON_ERROR_STOP on

INSERT INTO "ChargingStations" ("ocppConnectionName", "isOnline", "tenantId", "createdAt", "updatedAt")
VALUES ('cp001', false, 1, now(), now())
ON CONFLICT DO NOTHING;

INSERT INTO "Evses" ("stationId", "evseTypeId", "tenantId", "createdAt", "updatedAt")
SELECT cs.id, e, 1, now(), now()
FROM "ChargingStations" cs, generate_series(1, 2) AS e
WHERE cs."ocppConnectionName" = 'cp001' AND cs."tenantId" = 1
ON CONFLICT DO NOTHING;

-- connectorId is the 1.6 connector number (unique per station);
-- evseTypeConnectorId is the 2.x connector number (unique per EVSE).
INSERT INTO "Connectors" ("stationId", "evseId", "connectorId", "evseTypeConnectorId",
  status, "errorCode", "timestamp", "tenantId", "createdAt", "updatedAt")
SELECT ev."stationId", ev.id, ev."evseTypeId", 1,
  'Unknown', 'NoError', now(), 1, now(), now()
FROM "Evses" ev
JOIN "ChargingStations" cs ON cs.id = ev."stationId"
WHERE cs."ocppConnectionName" = 'cp001' AND ev."tenantId" = 1
ON CONFLICT DO NOTHING;

SELECT cs."ocppConnectionName" AS station, ev."evseTypeId" AS evse, c."connectorId", c."evseTypeConnectorId"
FROM "ChargingStations" cs
JOIN "Evses" ev ON ev."stationId" = cs.id
JOIN "Connectors" c ON c."evseId" = ev.id
WHERE cs."ocppConnectionName" = 'cp001'
ORDER BY ev."evseTypeId";
