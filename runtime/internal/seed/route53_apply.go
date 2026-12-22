package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func applyRoute53(ctx context.Context, store *state.SQLiteStore, fixture Route53Fixture) error {
	if len(fixture.HostedZones) == 0 {
		return nil
	}

	for i, zoneFix := range fixture.HostedZones {
		zoneID := strings.TrimSpace(zoneFix.ZoneID)
		if zoneID == "" {
			return fmt.Errorf("route53.hostedZones[%d].zoneId is required for seed stability", i)
		}
		zoneName := seedNormalizeRoute53ZoneName(zoneFix.Name)
		if zoneName == "" {
			return fmt.Errorf("route53.hostedZones[%d].name is required", i)
		}
		callerRef := strings.TrimSpace(zoneFix.CallerReference)
		if callerRef == "" {
			return fmt.Errorf("route53.hostedZones[%d].callerReference is required", i)
		}

		if existing, err := store.GetHostedZoneByCallerReference(ctx, callerRef); err == nil {
			if existing.ZoneID != zoneID {
				return fmt.Errorf("route53.hostedZones[%d] callerReference %q already bound to zone %q", i, callerRef, existing.ZoneID)
			}
		} else if !errors.Is(err, state.ErrRoute53ZoneNotFound) {
			return fmt.Errorf("route53.hostedZones[%d] %q: %w", i, zoneID, err)
		} else if _, err := store.GetHostedZone(ctx, zoneID); err == nil {
			return fmt.Errorf("route53.hostedZones[%d] %q already exists", i, zoneID)
		} else if !errors.Is(err, state.ErrRoute53ZoneNotFound) {
			return fmt.Errorf("route53.hostedZones[%d] %q: %w", i, zoneID, err)
		} else {
			now := time.Now().UTC().Format(time.RFC3339)
			zone := state.StoredRoute53HostedZone{
				ZoneID:          zoneID,
				Name:            zoneName,
				CallerReference: callerRef,
				Comment:         strings.TrimSpace(zoneFix.Comment),
				CreatedAt:       now,
			}
			if err := store.CreateHostedZone(ctx, zone); err != nil {
				return fmt.Errorf("route53.hostedZones[%d] %q: %w", i, zoneID, err)
			}
		}

		for j, rsFix := range zoneFix.RecordSets {
			recordType := strings.ToUpper(strings.TrimSpace(rsFix.Type))
			if recordType != "A" && recordType != "CNAME" {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d].type must be A or CNAME", i, j)
			}
			recordName := seedNormalizeRoute53RecordName(rsFix.Name, zoneName)
			if recordName == "" {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d].name is required", i, j)
			}
			if len(rsFix.Records) == 0 {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d].records is required", i, j)
			}
			if rsFix.TTL <= 0 {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d].ttl must be > 0", i, j)
			}
			if _, err := store.GetRecordSet(ctx, zoneID, recordName, recordType); err == nil {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d] %s %s already exists", i, j, recordName, recordType)
			} else if !errors.Is(err, state.ErrRoute53RecordNotFound) {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d]: %w", i, j, err)
			}
			recordsJSON, err := json.Marshal(rsFix.Records)
			if err != nil {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d]: marshal records: %w", i, j, err)
			}
			if err := store.UpsertRecordSet(ctx, state.StoredRoute53RecordSet{
				ZoneID:      zoneID,
				Name:        recordName,
				Type:        recordType,
				TTL:         rsFix.TTL,
				RecordsJSON: string(recordsJSON),
			}); err != nil {
				return fmt.Errorf("route53.hostedZones[%d].recordSets[%d]: %w", i, j, err)
			}
		}
	}

	return nil
}

func seedNormalizeRoute53ZoneName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if !strings.HasSuffix(name, ".") {
		name += "."
	}
	return name
}

func seedNormalizeRoute53RecordName(name, zoneName string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if strings.HasSuffix(name, ".") {
		return name
	}
	zoneName = seedNormalizeRoute53ZoneName(zoneName)
	if zoneName != "" && !strings.Contains(name, ".") {
		return name + "." + zoneName
	}
	if !strings.HasSuffix(name, ".") {
		name += "."
	}
	return name
}
