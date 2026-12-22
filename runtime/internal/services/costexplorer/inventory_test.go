package costexplorer

import (
	"context"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestSyncInventoryForDay_dynamoAndS3(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := store.PutTable(ctx, "t1", []byte(`{"TableName":"t1"}`)); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if err := SyncInventoryForDay(ctx, store, day); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListCostUsage(ctx, "2026-11-01", "2026-11-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("expected fixed inventory rows")
	}
}

func TestSyncInventoryForDay_registrarAndVPCFixed(t *testing.T) {
	store, err := state.OpenSQLite(config.State{Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	created := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	if err := store.CreateHostedZone(ctx, state.StoredRoute53HostedZone{
		ZoneID:          "ZDEMO",
		Name:            "example.com.",
		CallerReference: "demoapp-ref",
		PrivateZone:     false,
		CreatedAt:       created,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateVPC(ctx, state.StoredEC2VPC{
		VPCID: "vpc-demo", CIDRBlock: "10.0.0.0/16", State: "available", CreatedAt: created,
	}, state.StoredEC2RouteTable{RouteTableID: "rtb-main", CreatedAt: created}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateSubnet(ctx, state.StoredEC2Subnet{
		SubnetID: "subnet-1", VPCID: "vpc-demo", CIDRBlock: "10.0.1.0/24", AvailabilityZone: "us-east-1a", CreatedAt: created,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateAddress(ctx, state.StoredEC2Address{
		AllocationID: "eipalloc-1", Domain: "vpc", PublicIP: "203.0.113.1", CreatedAt: created,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateNatGateway(ctx, state.StoredEC2NatGateway{
		NatGatewayID:       "nat-demo",
		SubnetID:         "subnet-1",
		VPCID:            "vpc-demo",
		State:            "available",
		AllocationID:     "eipalloc-1",
		NetworkInterfaceID: "eni-nat",
		PrivateIP:        "10.0.0.1",
		PublicIP:         "203.0.113.1",
		ConnectivityType: "public",
		CreatedAt:        created,
	}); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	if err := SyncInventoryForDay(ctx, store, day); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListCostUsage(ctx, "2026-09-01", "2026-09-02")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, r := range rows {
		found[r.AWSService+"|"+r.UsageType] = true
	}
	for _, key := range []string{
		"Amazon Route 53|Fixed:HostedZone",
		"Amazon Registrar|Fixed:DomainMonthly",
		"Amazon VPC|Fixed:NATGatewayHrs",
	} {
		if !found[key] {
			t.Fatalf("missing fixed row %q; got %d rows", key, len(rows))
		}
	}
}
