package route53

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsroute53 "github.com/aws/aws-sdk-go-v2/service/route53"
	"github.com/aws/aws-sdk-go-v2/service/route53/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "hosted-zone-record-lifecycle", run: scenarioHostedZoneRecordLifecycle},
	{name: "cname-record-upsert", run: scenarioCnameRecordUpsert},
	{name: "delete-empty-hosted-zone", run: scenarioDeleteEmptyHostedZone},
}

func createHostedZoneInput(env *env, suffix string) (*awsroute53.CreateHostedZoneInput, string) {
	zoneName := env.zoneName(suffix)
	return &awsroute53.CreateHostedZoneInput{
		Name:            aws.String(zoneName),
		CallerReference: aws.String(env.callerReference(suffix)),
		HostedZoneConfig: &types.HostedZoneConfig{
			Comment:     aws.String("simulith verify"),
			PrivateZone: false,
		},
	}, zoneName
}

func scenarioHostedZoneRecordLifecycle(env *env) error {
	createIn, zoneName := createHostedZoneInput(env, "lifecycle")
	recordName := "www"
	recordType := types.RRTypeA
	recordValue := "203.0.113.10"
	ttl := int64(300)
	defer env.cleanupAWSHostedZone("", zoneName, []recordCleanup{{name: recordName, typ: string(recordType)}})

	simCreate, err := env.sim.CreateHostedZone(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create hosted zone: %w", err)
	}
	simZoneID := aws.ToString(simCreate.HostedZone.Id)
	if simZoneID == "" {
		return fmt.Errorf("simulith: missing hosted zone id")
	}

	simList, err := env.sim.ListHostedZones(env.ctx, &awsroute53.ListHostedZonesInput{})
	if err != nil {
		return fmt.Errorf("simulith list hosted zones: %w", err)
	}
	if !zoneInList(simList.HostedZones, zoneName) {
		return fmt.Errorf("simulith: zone %q not found in ListHostedZones", zoneName)
	}

	changeIn := changeRecordInput(simZoneID, "CREATE", recordName, zoneName, recordType, recordValue, ttl)
	simChange, err := env.sim.ChangeResourceRecordSets(env.ctx, changeIn)
	if err != nil {
		return fmt.Errorf("simulith change resource record sets: %w", err)
	}
	simChangeID := aws.ToString(simChange.ChangeInfo.Id)
	if err := assertHostedZoneReadAPIs(env, env.sim, simZoneID, zoneName, recordName, string(recordType), simChangeID); err != nil {
		return fmt.Errorf("simulith read apis: %w", err)
	}

	if env.skipAWS {
		if err := deleteRecordSet(env.sim, env.ctx, simZoneID, recordName, zoneName, recordType); err != nil {
			return fmt.Errorf("simulith cleanup a record: %w", err)
		}
		return nil
	}

	awsCreate, err := env.aws.CreateHostedZone(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create hosted zone: %w", err)
	}
	awsZoneID := aws.ToString(awsCreate.HostedZone.Id)
	env.registerAWSZone(awsZoneID, zoneName, []recordCleanup{{name: recordName, typ: string(recordType)}})

	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	awsList, err := env.aws.ListHostedZones(env.ctx, &awsroute53.ListHostedZonesInput{})
	if err != nil {
		return fmt.Errorf("aws list hosted zones: %w", err)
	}
	if !zoneInList(awsList.HostedZones, zoneName) {
		return fmt.Errorf("aws: zone %q not found in ListHostedZones", zoneName)
	}

	awsChangeIn := changeRecordInput(awsZoneID, "CREATE", recordName, zoneName, recordType, recordValue, ttl)
	awsChange, err := env.aws.ChangeResourceRecordSets(env.ctx, awsChangeIn)
	if err != nil {
		return fmt.Errorf("aws change resource record sets: %w", err)
	}
	if err := compareOutputs(awsChange, simChange); err != nil {
		return err
	}
	awsChangeID := aws.ToString(awsChange.ChangeInfo.Id)
	if err := assertHostedZoneReadAPIsMatch(env, awsZoneID, zoneName, recordName, string(recordType), awsChangeID, simZoneID, simChangeID); err != nil {
		return err
	}

	if err := cleanupAWSHostedZone(env, awsZoneID, zoneName, []recordCleanup{{name: recordName, typ: string(recordType)}}); err != nil {
		return err
	}
	env.untrackAWSZone(awsZoneID)

	if err := deleteRecordSet(env.sim, env.ctx, simZoneID, recordName, zoneName, recordType); err != nil {
		return fmt.Errorf("simulith cleanup a record: %w", err)
	}
	return nil
}

func scenarioCnameRecordUpsert(env *env) error {
	createIn, zoneName := createHostedZoneInput(env, "cname")
	recordName := "alias"
	recordType := types.RRTypeCname
	recordValue := "target.example.com."
	ttl := int64(300)
	defer env.cleanupAWSHostedZone("", zoneName, []recordCleanup{{name: recordName, typ: string(recordType)}})

	simCreate, err := env.sim.CreateHostedZone(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create hosted zone: %w", err)
	}
	simZoneID := aws.ToString(simCreate.HostedZone.Id)
	if simZoneID == "" {
		return fmt.Errorf("simulith: missing hosted zone id")
	}

	changeIn := changeRecordInput(simZoneID, "CREATE", recordName, zoneName, recordType, recordValue, ttl)
	simChange, err := env.sim.ChangeResourceRecordSets(env.ctx, changeIn)
	if err != nil {
		return fmt.Errorf("simulith change resource record sets: %w", err)
	}

	if env.skipAWS {
		if err := deleteRecordSet(env.sim, env.ctx, simZoneID, recordName, zoneName, recordType); err != nil {
			return fmt.Errorf("simulith cleanup cname record: %w", err)
		}
		return nil
	}

	awsCreate, err := env.aws.CreateHostedZone(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create hosted zone: %w", err)
	}
	awsZoneID := aws.ToString(awsCreate.HostedZone.Id)
	env.registerAWSZone(awsZoneID, zoneName, []recordCleanup{{name: recordName, typ: string(recordType)}})

	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	awsChangeIn := changeRecordInput(awsZoneID, "CREATE", recordName, zoneName, recordType, recordValue, ttl)
	awsChange, err := env.aws.ChangeResourceRecordSets(env.ctx, awsChangeIn)
	if err != nil {
		return fmt.Errorf("aws change resource record sets: %w", err)
	}
	if err := compareOutputs(awsChange, simChange); err != nil {
		return err
	}

	if err := cleanupAWSHostedZone(env, awsZoneID, zoneName, []recordCleanup{{name: recordName, typ: string(recordType)}}); err != nil {
		return err
	}
	env.untrackAWSZone(awsZoneID)

	if err := deleteRecordSet(env.sim, env.ctx, simZoneID, recordName, zoneName, recordType); err != nil {
		return fmt.Errorf("simulith cleanup cname record: %w", err)
	}
	return nil
}

func scenarioDeleteEmptyHostedZone(env *env) error {
	createIn, zoneName := createHostedZoneInput(env, "delete")
	defer env.cleanupAWSHostedZone("", zoneName, nil)

	simCreate, err := env.sim.CreateHostedZone(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create hosted zone: %w", err)
	}
	simZoneID := aws.ToString(simCreate.HostedZone.Id)
	if simZoneID == "" {
		return fmt.Errorf("simulith: missing hosted zone id")
	}

	if env.skipAWS {
		if _, err := env.sim.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(simZoneID)}); err != nil {
			return fmt.Errorf("simulith get hosted zone: %w", err)
		}
		if _, err := env.sim.DeleteHostedZone(env.ctx, &awsroute53.DeleteHostedZoneInput{Id: aws.String(simZoneID)}); err != nil {
			return fmt.Errorf("simulith delete hosted zone: %w", err)
		}
		if _, err := env.sim.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(simZoneID)}); err == nil {
			return fmt.Errorf("simulith: hosted zone still present after delete")
		}
		return nil
	}

	awsCreate, err := env.aws.CreateHostedZone(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create hosted zone: %w", err)
	}
	awsZoneID := aws.ToString(awsCreate.HostedZone.Id)
	env.registerAWSZone(awsZoneID, zoneName, nil)
	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	awsGet, err := env.aws.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(awsZoneID)})
	if err != nil {
		return fmt.Errorf("aws get hosted zone: %w", err)
	}
	simGet, err := env.sim.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(simZoneID)})
	if err != nil {
		return fmt.Errorf("simulith get hosted zone: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	awsDel, err := env.aws.DeleteHostedZone(env.ctx, &awsroute53.DeleteHostedZoneInput{Id: aws.String(awsZoneID)})
	if err != nil {
		return fmt.Errorf("aws delete hosted zone: %w", err)
	}
	simDel, err := env.sim.DeleteHostedZone(env.ctx, &awsroute53.DeleteHostedZoneInput{Id: aws.String(simZoneID)})
	if err != nil {
		return fmt.Errorf("simulith delete hosted zone: %w", err)
	}
	if err := compareOutputs(awsDel, simDel); err != nil {
		return err
	}
	env.untrackAWSZone(awsZoneID)

	if _, err := env.aws.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(awsZoneID)}); err == nil {
		return fmt.Errorf("aws: hosted zone still present after delete")
	}
	return nil
}

func assertHostedZoneReadAPIs(env *env, client *awsroute53.Client, zoneID, zoneName, recordName, recordType, changeID string) error {
	if _, err := client.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(zoneID)}); err != nil {
		return fmt.Errorf("get hosted zone: %w", err)
	}
	fqdn := normalizeRecordName(recordName, zoneName)
	if _, err := client.ListResourceRecordSets(env.ctx, &awsroute53.ListResourceRecordSetsInput{
		HostedZoneId:    aws.String(zoneID),
		StartRecordName: aws.String(fqdn),
		StartRecordType: types.RRType(recordType),
		MaxItems:        aws.Int32(100),
	}); err != nil {
		return fmt.Errorf("list resource record sets: %w", err)
	}
	if changeID != "" {
		if _, err := client.GetChange(env.ctx, &awsroute53.GetChangeInput{Id: aws.String(changeID)}); err != nil {
			return fmt.Errorf("get change: %w", err)
		}
	}
	return nil
}

func assertHostedZoneReadAPIsMatch(env *env, awsZoneID, zoneName, recordName, recordType, awsChangeID, simZoneID, simChangeID string) error {
	awsGet, err := env.aws.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(awsZoneID)})
	if err != nil {
		return fmt.Errorf("aws get hosted zone: %w", err)
	}
	simGet, err := env.sim.GetHostedZone(env.ctx, &awsroute53.GetHostedZoneInput{Id: aws.String(simZoneID)})
	if err != nil {
		return fmt.Errorf("simulith get hosted zone: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	fqdn := normalizeRecordName(recordName, zoneName)
	rrType := types.RRType(recordType)
	listIn := &awsroute53.ListResourceRecordSetsInput{
		HostedZoneId:    aws.String("placeholder"),
		StartRecordName: aws.String(fqdn),
		StartRecordType: rrType,
		MaxItems:        aws.Int32(100),
	}
	listIn.HostedZoneId = aws.String(awsZoneID)
	awsList, err := env.aws.ListResourceRecordSets(env.ctx, listIn)
	if err != nil {
		return fmt.Errorf("aws list resource record sets: %w", err)
	}
	listIn.HostedZoneId = aws.String(simZoneID)
	simList, err := env.sim.ListResourceRecordSets(env.ctx, listIn)
	if err != nil {
		return fmt.Errorf("simulith list resource record sets: %w", err)
	}
	if err := compareOutputs(awsList, simList); err != nil {
		return err
	}

	if awsChangeID != "" && simChangeID != "" {
		awsChange, err := env.aws.GetChange(env.ctx, &awsroute53.GetChangeInput{Id: aws.String(awsChangeID)})
		if err != nil {
			return fmt.Errorf("aws get change: %w", err)
		}
		simChange, err := env.sim.GetChange(env.ctx, &awsroute53.GetChangeInput{Id: aws.String(simChangeID)})
		if err != nil {
			return fmt.Errorf("simulith get change: %w", err)
		}
		if err := compareOutputs(awsChange, simChange); err != nil {
			return err
		}
	}
	return nil
}

func changeRecordInput(zoneID, action, recordName, zoneName string, recordType types.RRType, value string, ttl int64) *awsroute53.ChangeResourceRecordSetsInput {
	fqdn := normalizeRecordName(recordName, zoneName)
	return &awsroute53.ChangeResourceRecordSetsInput{
		HostedZoneId: aws.String(zoneID),
		ChangeBatch: &types.ChangeBatch{
			Comment: aws.String("simulith verify"),
			Changes: []types.Change{
				{
					Action: types.ChangeAction(action),
					ResourceRecordSet: &types.ResourceRecordSet{
						Name: aws.String(fqdn),
						Type: recordType,
						TTL:  aws.Int64(ttl),
						ResourceRecords: []types.ResourceRecord{
							{Value: aws.String(value)},
						},
					},
				},
			},
		},
	}
}

func normalizeRecordName(name, zoneName string) string {
	name = strings.TrimSpace(name)
	if strings.HasSuffix(name, ".") {
		return name
	}
	zoneName = strings.TrimSpace(zoneName)
	if !strings.HasSuffix(zoneName, ".") {
		zoneName += "."
	}
	if !strings.Contains(name, ".") {
		return name + "." + zoneName
	}
	return name + "."
}

func zoneInList(zones []types.HostedZone, zoneName string) bool {
	for _, zone := range zones {
		if aws.ToString(zone.Name) == zoneName {
			return true
		}
	}
	return false
}

func deleteRecordSet(client *awsroute53.Client, ctx context.Context, zoneID, recordName, zoneName string, recordType types.RRType) error {
	fqdn := normalizeRecordName(recordName, zoneName)
	_, err := client.ChangeResourceRecordSets(ctx, &awsroute53.ChangeResourceRecordSetsInput{
		HostedZoneId: aws.String(zoneID),
		ChangeBatch: &types.ChangeBatch{
			Changes: []types.Change{
				{
					Action: types.ChangeActionDelete,
					ResourceRecordSet: &types.ResourceRecordSet{
						Name: aws.String(fqdn),
						Type: recordType,
						TTL:  aws.Int64(300),
						ResourceRecords: []types.ResourceRecord{
							{Value: aws.String(recordValueForType(recordType))},
						},
					},
				},
			},
		},
	})
	return err
}

func recordValueForType(recordType types.RRType) string {
	switch recordType {
	case types.RRTypeCname:
		return "target.example.com."
	default:
		return "203.0.113.10"
	}
}

func (env *env) cleanupAWSHostedZone(zoneID, zoneName string, records []recordCleanup) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	if zoneID == "" {
		for _, item := range env.awsZones {
			if item.zoneName == zoneName {
				zoneID = item.zoneID
				if len(records) == 0 {
					records = item.records
				}
				break
			}
		}
	}
	if zoneID == "" {
		return
	}
	if err := cleanupAWSHostedZone(env, zoneID, zoneName, records); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS hosted zone %q: %v\n", zoneID, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, zoneID)
		}
		return
	}
	env.untrackAWSZone(zoneID)
}

func cleanupAWSHostedZone(env *env, zoneID, zoneName string, records []recordCleanup) error {
	if env.skipAWS || env.aws == nil || zoneID == "" {
		return nil
	}
	for _, rec := range records {
		fqdn := normalizeRecordName(rec.name, zoneName)
		_, err := env.aws.ChangeResourceRecordSets(env.ctx, &awsroute53.ChangeResourceRecordSetsInput{
			HostedZoneId: aws.String(zoneID),
			ChangeBatch: &types.ChangeBatch{
				Changes: []types.Change{
					{
						Action: types.ChangeActionDelete,
						ResourceRecordSet: &types.ResourceRecordSet{
							Name: aws.String(fqdn),
							Type: types.RRType(rec.typ),
							TTL:  aws.Int64(300),
							ResourceRecords: []types.ResourceRecord{
								{Value: aws.String(recordValueForType(types.RRType(rec.typ)))},
							},
						},
					},
				},
			},
		})
		if err != nil {
			var invalidBatch *types.InvalidChangeBatch
			if !errors.As(err, &invalidBatch) {
				return fmt.Errorf("delete record %s: %w", fqdn, err)
			}
		}
	}
	_, err := env.aws.DeleteHostedZone(env.ctx, &awsroute53.DeleteHostedZoneInput{
		Id: aws.String(zoneID),
	})
	if err != nil {
		var notFound *types.NoSuchHostedZone
		if errors.As(err, &notFound) {
			return nil
		}
		return err
	}
	return nil
}

func compareOutputs(awsOut, simOut any) error {
	awsJSON, err := compare.MarshalOutput(awsOut)
	if err != nil {
		return fmt.Errorf("marshal aws output: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut)
	if err != nil {
		return fmt.Errorf("marshal simulith output: %w", err)
	}
	ok, diff, detail := compare.EqualRoute53WithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
