package cloudwatchdashboards

import (
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "put-get-dashboard", run: scenarioPutGetDashboard},
	{name: "list-dashboards", run: scenarioListDashboards},
	{name: "delete-dashboards", run: scenarioDeleteDashboards},
}

const sampleDashboardBody = `{"widgets":[{"type":"text","properties":{"markdown":"Simulith verify dashboard"}}]}`

func putDashboardInput(name string) *cloudwatch.PutDashboardInput {
	return &cloudwatch.PutDashboardInput{
		DashboardName: aws.String(name),
		DashboardBody: aws.String(sampleDashboardBody),
	}
}

func scenarioPutGetDashboard(env *env) error {
	name := env.dashboardName("get")
	defer env.cleanupAWSDashboard(name)

	if _, err := env.sim.PutDashboard(env.ctx, putDashboardInput(name)); err != nil {
		return fmt.Errorf("simulith put dashboard: %w", err)
	}

	simGet, err := env.sim.GetDashboard(env.ctx, &cloudwatch.GetDashboardInput{
		DashboardName: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("simulith get dashboard: %w", err)
	}
	if aws.ToString(simGet.DashboardBody) != sampleDashboardBody {
		return fmt.Errorf("simulith: unexpected dashboard body")
	}
	simGetSnapshot := simGet

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.PutDashboard(env.ctx, putDashboardInput(name)); err != nil {
		return fmt.Errorf("aws put dashboard: %w", err)
	}
	env.registerAWSDashboard(name)

	awsGet, err := env.aws.GetDashboard(env.ctx, &cloudwatch.GetDashboardInput{
		DashboardName: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("aws get dashboard: %w", err)
	}
	return compareOutputs(awsGet, simGetSnapshot)
}

func scenarioListDashboards(env *env) error {
	nameA := env.dashboardName("list-a")
	nameB := env.dashboardName("list-b")
	defer env.cleanupAWSDashboard(nameA)
	defer env.cleanupAWSDashboard(nameB)

	for _, name := range []string{nameA, nameB} {
		if _, err := env.sim.PutDashboard(env.ctx, putDashboardInput(name)); err != nil {
			return fmt.Errorf("simulith put dashboard %q: %w", name, err)
		}
	}

	prefix := env.dashboardPrefix()
	simList, err := env.sim.ListDashboards(env.ctx, &cloudwatch.ListDashboardsInput{
		DashboardNamePrefix: aws.String(prefix),
	})
	if err != nil {
		return fmt.Errorf("simulith list dashboards: %w", err)
	}
	if !dashboardInList(simList.DashboardEntries, nameA) || !dashboardInList(simList.DashboardEntries, nameB) {
		return fmt.Errorf("simulith: expected dashboards under prefix %q", prefix)
	}

	if env.skipAWS {
		return nil
	}

	for _, name := range []string{nameA, nameB} {
		if _, err := env.aws.PutDashboard(env.ctx, putDashboardInput(name)); err != nil {
			return fmt.Errorf("aws put dashboard %q: %w", name, err)
		}
		env.registerAWSDashboard(name)
	}

	awsList, err := env.aws.ListDashboards(env.ctx, &cloudwatch.ListDashboardsInput{
		DashboardNamePrefix: aws.String(prefix),
	})
	if err != nil {
		return fmt.Errorf("aws list dashboards: %w", err)
	}
	if len(awsList.DashboardEntries) < 2 {
		return fmt.Errorf("aws: expected at least 2 dashboards under prefix %q", prefix)
	}
	return nil
}

func scenarioDeleteDashboards(env *env) error {
	name := env.dashboardName("delete")
	defer env.cleanupAWSDashboard(name)

	if _, err := env.sim.PutDashboard(env.ctx, putDashboardInput(name)); err != nil {
		return fmt.Errorf("simulith put dashboard: %w", err)
	}

	if _, err := env.sim.DeleteDashboards(env.ctx, &cloudwatch.DeleteDashboardsInput{
		DashboardNames: []string{name},
	}); err != nil {
		return fmt.Errorf("simulith delete dashboards: %w", err)
	}
	if err := assertDashboardGoneSim(env, name); err != nil {
		return err
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.PutDashboard(env.ctx, putDashboardInput(name)); err != nil {
		return fmt.Errorf("aws put dashboard: %w", err)
	}
	env.registerAWSDashboard(name)

	if _, err := env.aws.DeleteDashboards(env.ctx, &cloudwatch.DeleteDashboardsInput{
		DashboardNames: []string{name},
	}); err != nil {
		return fmt.Errorf("aws delete dashboards: %w", err)
	}
	env.unregisterAWSDashboard(name)
	return assertDashboardGoneAWS(env, name)
}

func dashboardInList(entries []types.DashboardEntry, name string) bool {
	for _, entry := range entries {
		if aws.ToString(entry.DashboardName) == name {
			return true
		}
	}
	return false
}

func assertDashboardGoneSim(env *env, name string) error {
	_, err := env.sim.GetDashboard(env.ctx, &cloudwatch.GetDashboardInput{
		DashboardName: aws.String(name),
	})
	if err == nil {
		return fmt.Errorf("simulith: dashboard %q still present after delete", name)
	}
	return nil
}

func assertDashboardGoneAWS(env *env, name string) error {
	_, err := env.aws.GetDashboard(env.ctx, &cloudwatch.GetDashboardInput{
		DashboardName: aws.String(name),
	})
	if err == nil {
		return fmt.Errorf("aws: dashboard %q still present after delete", name)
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
	ok, diff, detail := compare.EqualCloudWatchDashboardsWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
