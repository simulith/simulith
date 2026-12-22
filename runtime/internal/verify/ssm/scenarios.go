package ssm

import (
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsssm "github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/smithy-go"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "put-get-parameter", run: scenarioPutGetParameter},
	{name: "put-overwrite", run: scenarioPutOverwrite},
	{name: "get-parameters-batch", run: scenarioGetParametersBatch},
	{name: "get-parameters-by-path", run: scenarioGetParametersByPath},
	{name: "delete-parameter", run: scenarioDeleteParameter},
	{name: "delete-parameters", run: scenarioDeleteParameters},
	{name: "describe-parameters", run: scenarioDescribeParameters},
	{name: "secure-string", run: scenarioSecureString},
	{name: "parameter-tags", run: scenarioParameterTags},
	{name: "parameter-tier", run: scenarioParameterTier},
	{name: "missing-parameter", run: scenarioMissingParameter},
}

func scenarioPutGetParameter(env *env) error {
	name := env.paramName("put-get")
	defer env.cleanupAWS(name)

	value := "verify-value-1"
	if err := putParameterBoth(env, name, value, false); err != nil {
		return err
	}

	input := &awsssm.GetParameterInput{Name: aws.String(name)}
	simOut, err := env.sim.GetParameter(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith get parameter: %w", err)
	}
	if env.skipAWS {
		if simOut.Parameter == nil || aws.ToString(simOut.Parameter.Value) != value {
			return fmt.Errorf("simulith: unexpected parameter value")
		}
		return nil
	}

	awsOut, err := env.aws.GetParameter(env.ctx, input)
	if err != nil {
		return fmt.Errorf("aws get parameter: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioPutOverwrite(env *env) error {
	name := env.paramName("overwrite")
	defer env.cleanupAWS(name)

	if err := putParameterBoth(env, name, "first", false); err != nil {
		return err
	}
	if err := putParameterBoth(env, name, "second", true); err != nil {
		return err
	}

	input := &awsssm.GetParameterInput{Name: aws.String(name)}
	simOut, err := env.sim.GetParameter(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith get parameter: %w", err)
	}
	if env.skipAWS {
		if aws.ToString(simOut.Parameter.Value) != "second" {
			return fmt.Errorf("simulith: overwrite value mismatch")
		}
		return nil
	}

	awsOut, err := env.aws.GetParameter(env.ctx, input)
	if err != nil {
		return fmt.Errorf("aws get parameter: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioGetParametersBatch(env *env) error {
	nameA := env.paramName("batch/a")
	nameB := env.paramName("batch/b")
	defer func() {
		env.cleanupAWS(nameA)
		env.cleanupAWS(nameB)
		env.cleanupSimParam(nameA)
		env.cleanupSimParam(nameB)
	}()

	if err := putParameterBoth(env, nameA, "alpha", false); err != nil {
		return err
	}
	if err := putParameterBoth(env, nameB, "beta", false); err != nil {
		return err
	}

	input := &awsssm.GetParametersInput{
		Names: []string{nameA, nameB},
	}
	simOut, err := env.sim.GetParameters(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith get parameters: %w", err)
	}
	if env.skipAWS {
		if len(simOut.Parameters) != 2 {
			return fmt.Errorf("simulith: expected 2 parameters, got %d", len(simOut.Parameters))
		}
		return nil
	}

	awsOut, err := env.aws.GetParameters(env.ctx, input)
	if err != nil {
		return fmt.Errorf("aws get parameters: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioGetParametersByPath(env *env) error {
	prefix := env.paramBase + "/path-app"
	nameA := prefix + "/cfg-a"
	nameB := prefix + "/cfg-b"
	defer func() {
		env.cleanupAWS(nameA)
		env.cleanupAWS(nameB)
	}()

	if err := putParameterBoth(env, nameA, "cfg-a-val", false); err != nil {
		return err
	}
	if err := putParameterBoth(env, nameB, "cfg-b-val", false); err != nil {
		return err
	}

	input := &awsssm.GetParametersByPathInput{
		Path:      aws.String(prefix),
		Recursive: aws.Bool(true),
	}
	simOut, err := env.sim.GetParametersByPath(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith get parameters by path: %w", err)
	}
	if env.skipAWS {
		if len(simOut.Parameters) < 2 {
			return fmt.Errorf("simulith: expected at least 2 parameters under path, got %d", len(simOut.Parameters))
		}
		return nil
	}

	awsOut, err := env.aws.GetParametersByPath(env.ctx, input)
	if err != nil {
		return fmt.Errorf("aws get parameters by path: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioDeleteParameter(env *env) error {
	name := env.paramName("delete")
	defer env.cleanupAWS(name)

	if err := putParameterBoth(env, name, "to-delete", false); err != nil {
		return err
	}

	delInput := &awsssm.DeleteParameterInput{Name: aws.String(name)}
	if _, err := env.sim.DeleteParameter(env.ctx, delInput); err != nil {
		return fmt.Errorf("simulith delete parameter: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.DeleteParameter(env.ctx, delInput); err != nil {
			return fmt.Errorf("aws delete parameter: %w", err)
		}
		env.untrackAWSParam(name)
	}

	_, err := env.sim.GetParameter(env.ctx, &awsssm.GetParameterInput{Name: aws.String(name)})
	if err == nil {
		return fmt.Errorf("simulith: expected parameter not found after delete")
	}
	var notFound *types.ParameterNotFound
	if !errors.As(err, &notFound) {
		return fmt.Errorf("simulith get after delete: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	_, err = env.aws.GetParameter(env.ctx, &awsssm.GetParameterInput{Name: aws.String(name)})
	if err == nil {
		return fmt.Errorf("aws: expected parameter not found after delete")
	}
	if !errors.As(err, &notFound) {
		return fmt.Errorf("aws get after delete: %w", err)
	}
	return nil
}

func scenarioDeleteParameters(env *env) error {
	nameA := env.paramName("del-batch/a")
	nameB := env.paramName("del-batch/b")
	missing := env.paramName("del-batch/missing")
	defer func() {
		env.cleanupAWS(nameA)
		env.cleanupAWS(nameB)
	}()

	if err := putParameterBoth(env, nameA, "alpha", false); err != nil {
		return err
	}
	if err := putParameterBoth(env, nameB, "beta", false); err != nil {
		return err
	}

	input := &awsssm.DeleteParametersInput{
		Names: []string{nameA, nameB, missing},
	}
	simOut, err := env.sim.DeleteParameters(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith delete parameters: %w", err)
	}
	if env.skipAWS {
		if len(simOut.DeletedParameters) != 2 {
			return fmt.Errorf("simulith: expected 2 deleted, got %d", len(simOut.DeletedParameters))
		}
		if len(simOut.InvalidParameters) != 1 || simOut.InvalidParameters[0] != missing {
			return fmt.Errorf("simulith: invalid parameters: %v", simOut.InvalidParameters)
		}
	} else {
		awsOut, err := env.aws.DeleteParameters(env.ctx, input)
		if err != nil {
			return fmt.Errorf("aws delete parameters: %w", err)
		}
		if err := compareOutputs(awsOut, simOut); err != nil {
			return err
		}
		env.untrackAWSParam(nameA)
		env.untrackAWSParam(nameB)
	}

	for _, name := range []string{nameA, nameB} {
		_, err := env.sim.GetParameter(env.ctx, &awsssm.GetParameterInput{Name: aws.String(name)})
		if err == nil {
			return fmt.Errorf("simulith: expected not found after batch delete: %s", name)
		}
		var notFound *types.ParameterNotFound
		if !errors.As(err, &notFound) {
			return fmt.Errorf("simulith get after batch delete %s: %w", name, err)
		}
	}
	if env.skipAWS {
		return nil
	}

	for _, name := range []string{nameA, nameB} {
		_, err := env.aws.GetParameter(env.ctx, &awsssm.GetParameterInput{Name: aws.String(name)})
		if err == nil {
			return fmt.Errorf("aws: expected not found after batch delete: %s", name)
		}
		var notFound *types.ParameterNotFound
		if !errors.As(err, &notFound) {
			return fmt.Errorf("aws get after batch delete %s: %w", name, err)
		}
	}
	return nil
}

func scenarioDescribeParameters(env *env) error {
	nameA := env.paramName("describe/a")
	nameB := env.paramName("describe/b")
	describePrefix := env.paramBase + "/describe/"
	defer func() {
		env.cleanupAWS(nameA)
		env.cleanupAWS(nameB)
		env.cleanupSimParam(nameA)
		env.cleanupSimParam(nameB)
	}()

	if err := putParameterBoth(env, nameA, "desc-a", false); err != nil {
		return err
	}
	if err := putParameterBoth(env, nameB, "desc-b", false); err != nil {
		return err
	}

	input := &awsssm.DescribeParametersInput{
		ParameterFilters: []types.ParameterStringFilter{
			{
				Key:    aws.String("Name"),
				Option: aws.String("BeginsWith"),
				Values: []string{describePrefix},
			},
		},
	}
	simOut, err := env.sim.DescribeParameters(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith describe parameters: %w", err)
	}
	typeInput := &awsssm.DescribeParametersInput{
		ParameterFilters: []types.ParameterStringFilter{
			{Key: aws.String("Name"), Option: aws.String("BeginsWith"), Values: []string{describePrefix}},
			{Key: aws.String("Type"), Option: aws.String("Equals"), Values: []string{"String"}},
		},
	}
	simType, err := env.sim.DescribeParameters(env.ctx, typeInput)
	if err != nil {
		return fmt.Errorf("simulith describe parameters type filter: %w", err)
	}
	if len(simType.Parameters) < 2 {
		return fmt.Errorf("simulith describe parameters type filter: expected at least 2, got %d", len(simType.Parameters))
	}

	if env.skipAWS {
		if len(simOut.Parameters) < 2 {
			return fmt.Errorf("simulith describe parameters: expected at least 2, got %d", len(simOut.Parameters))
		}
		return nil
	}

	awsOut, err := env.aws.DescribeParameters(env.ctx, input)
	if err != nil {
		return fmt.Errorf("aws describe parameters: %w", err)
	}
	if err := compareOutputs(awsOut, simOut); err != nil {
		return err
	}
	awsType, err := env.aws.DescribeParameters(env.ctx, typeInput)
	if err != nil {
		return fmt.Errorf("aws describe parameters type filter: %w", err)
	}
	return compareOutputs(awsType, simType)
}

func scenarioSecureString(env *env) error {
	name := env.paramName("secure")
	defer env.cleanupAWS(name)

	value := "secret-verify-value"
	simPut := &awsssm.PutParameterInput{
		Name:  aws.String(name),
		Value: aws.String(value),
		Type:  types.ParameterTypeSecureString,
	}
	if _, err := env.sim.PutParameter(env.ctx, simPut); err != nil {
		return fmt.Errorf("simulith put secure string: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PutParameter(env.ctx, simPut); err != nil {
			return fmt.Errorf("aws put secure string: %w", err)
		}
		env.registerAWSParam(name)
	}

	getInput := &awsssm.GetParameterInput{
		Name:           aws.String(name),
		WithDecryption: aws.Bool(true),
	}
	simOut, err := env.sim.GetParameter(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("simulith get secure string: %w", err)
	}
	if env.skipAWS {
		if simOut.Parameter == nil || aws.ToString(simOut.Parameter.Value) != value {
			return fmt.Errorf("simulith: unexpected decrypted secure value")
		}
		if simOut.Parameter.Type != types.ParameterTypeSecureString {
			return fmt.Errorf("simulith: expected SecureString type")
		}
		return nil
	}

	awsOut, err := env.aws.GetParameter(env.ctx, getInput)
	if err != nil {
		return fmt.Errorf("aws get secure string: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func scenarioParameterTags(env *env) error {
	name := env.paramName("tags")
	defer env.cleanupAWS(name)

	if err := putParameterBoth(env, name, "tagged-value", false); err != nil {
		return err
	}

	addInput := &awsssm.AddTagsToResourceInput{
		ResourceType: types.ResourceTypeForTaggingParameter,
		ResourceId:   aws.String(name),
		Tags: []types.Tag{
			{Key: aws.String("Environment"), Value: aws.String("verify")},
			{Key: aws.String("Owner"), Value: aws.String("simulith")},
		},
	}
	if _, err := env.sim.AddTagsToResource(env.ctx, addInput); err != nil {
		return fmt.Errorf("simulith add tags: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.AddTagsToResource(env.ctx, addInput); err != nil {
			return fmt.Errorf("aws add tags: %w", err)
		}
	}

	listInput := &awsssm.ListTagsForResourceInput{
		ResourceType: types.ResourceTypeForTaggingParameter,
		ResourceId:   aws.String(name),
	}
	simList, err := env.sim.ListTagsForResource(env.ctx, listInput)
	if err != nil {
		return fmt.Errorf("simulith list tags: %w", err)
	}
	if env.skipAWS {
		if len(simList.TagList) != 2 {
			return fmt.Errorf("simulith list tags: expected 2, got %d", len(simList.TagList))
		}
	} else {
		awsList, err := env.aws.ListTagsForResource(env.ctx, listInput)
		if err != nil {
			return fmt.Errorf("aws list tags: %w", err)
		}
		if err := compareOutputs(awsList, simList); err != nil {
			return err
		}
	}

	removeInput := &awsssm.RemoveTagsFromResourceInput{
		ResourceType: types.ResourceTypeForTaggingParameter,
		ResourceId:   aws.String(name),
		TagKeys:      []string{"Owner"},
	}
	if _, err := env.sim.RemoveTagsFromResource(env.ctx, removeInput); err != nil {
		return fmt.Errorf("simulith remove tags: %w", err)
	}
	if !env.skipAWS {
		awsRemove, err := env.aws.RemoveTagsFromResource(env.ctx, removeInput)
		if err != nil {
			return fmt.Errorf("aws remove tags: %w", err)
		}
		simRemove, err := env.sim.RemoveTagsFromResource(env.ctx, removeInput)
		if err != nil {
			return fmt.Errorf("simulith remove tags again: %w", err)
		}
		if err := compareOutputs(awsRemove, simRemove); err != nil {
			return err
		}
		simAfter, err := env.sim.ListTagsForResource(env.ctx, listInput)
		if err != nil {
			return fmt.Errorf("simulith list tags after remove: %w", err)
		}
		awsAfter, err := env.aws.ListTagsForResource(env.ctx, listInput)
		if err != nil {
			return fmt.Errorf("aws list tags after remove: %w", err)
		}
		return compareOutputs(awsAfter, simAfter)
	}

	simAfter, err := env.sim.ListTagsForResource(env.ctx, listInput)
	if err != nil {
		return fmt.Errorf("simulith list tags after remove: %w", err)
	}
	if len(simAfter.TagList) != 1 {
		return fmt.Errorf("simulith list tags after remove: expected 1, got %d", len(simAfter.TagList))
	}
	return nil
}

func scenarioParameterTier(env *env) error {
	name := env.paramName("tier")
	defer env.cleanupAWS(name)

	tier := types.ParameterTierStandard
	putInput := &awsssm.PutParameterInput{
		Name:      aws.String(name),
		Value:     aws.String("tier-value"),
		Type:      types.ParameterTypeString,
		Tier:      tier,
		Overwrite: aws.Bool(true),
	}
	if _, err := env.sim.PutParameter(env.ctx, putInput); err != nil {
		return fmt.Errorf("simulith put parameter with tier: %w", err)
	}

	descInput := &awsssm.DescribeParametersInput{
		ParameterFilters: []types.ParameterStringFilter{{
			Key:    aws.String("Name"),
			Option: aws.String("Equals"),
			Values: []string{name},
		}},
	}
	if env.skipAWS {
		simDesc, err := env.sim.DescribeParameters(env.ctx, descInput)
		if err != nil {
			return fmt.Errorf("simulith describe parameters: %w", err)
		}
		if len(simDesc.Parameters) != 1 || simDesc.Parameters[0].Tier != types.ParameterTierStandard {
			return fmt.Errorf("simulith describe tier: %+v", simDesc.Parameters)
		}
		return nil
	}

	if _, err := env.aws.PutParameter(env.ctx, putInput); err != nil {
		return fmt.Errorf("aws put parameter with tier: %w", err)
	}
	env.registerAWSParam(name)

	simDesc, err := env.sim.DescribeParameters(env.ctx, descInput)
	if err != nil {
		return fmt.Errorf("simulith describe parameters: %w", err)
	}
	awsDesc, err := env.aws.DescribeParameters(env.ctx, descInput)
	if err != nil {
		return fmt.Errorf("aws describe parameters: %w", err)
	}
	return compareOutputs(awsDesc, simDesc)
}

func scenarioMissingParameter(env *env) error {
	name := env.paramName("missing")
	input := &awsssm.GetParameterInput{Name: aws.String(name)}
	_, simErr := env.sim.GetParameter(env.ctx, input)
	if err := requireAPICode(simErr, "ParameterNotFound"); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	_, awsErr := env.aws.GetParameter(env.ctx, input)
	if err := requireAPICode(awsErr, "ParameterNotFound"); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func requireAPICode(err error, code string) error {
	var apiErr smithy.APIError
	if err == nil || !errors.As(err, &apiErr) || apiErr.ErrorCode() != code {
		return fmt.Errorf("expected %s, got %v", code, err)
	}
	return nil
}

func (env *env) paramName(suffix string) string {
	return fmt.Sprintf("%s/%s", env.paramBase, suffix)
}

func (env *env) cleanupSimParam(name string) {
	if env.sim == nil {
		return
	}
	_, err := env.sim.DeleteParameter(env.ctx, &awsssm.DeleteParameterInput{Name: aws.String(name)})
	if err != nil {
		var notFound *types.ParameterNotFound
		if errors.As(err, &notFound) {
			return
		}
	}
}

func (env *env) cleanupAWS(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	_, err := env.aws.DeleteParameter(env.ctx, &awsssm.DeleteParameterInput{Name: aws.String(name)})
	if err != nil {
		var notFound *types.ParameterNotFound
		if errors.As(err, &notFound) {
			env.untrackAWSParam(name)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS parameter %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, name)
		}
		return
	}
	env.untrackAWSParam(name)
}

func putParameterBoth(env *env, name, value string, overwrite bool) error {
	simIn := &awsssm.PutParameterInput{
		Name:      aws.String(name),
		Value:     aws.String(value),
		Type:      types.ParameterTypeString,
		Overwrite: aws.Bool(overwrite),
	}
	if _, err := env.sim.PutParameter(env.ctx, simIn); err != nil {
		return fmt.Errorf("simulith put parameter: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.PutParameter(env.ctx, simIn); err != nil {
		return fmt.Errorf("aws put parameter: %w", err)
	}
	env.registerAWSParam(name)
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
	ok, diff, detail := compare.EqualSSMWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
