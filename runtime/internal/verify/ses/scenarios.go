package ses

import (
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsses "github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "identity-template-lifecycle", run: scenarioIdentityTemplateLifecycle},
	{name: "send-templated-email", run: scenarioSendTemplatedEmail},
}

func scenarioIdentityTemplateLifecycle(env *env) error {
	email := env.email("otp")
	tmplName := env.templateName("otp")
	defer env.cleanupAWSEmail(email)
	defer env.cleanupAWSTemplate(tmplName)

	if _, err := env.sim.VerifyEmailIdentity(env.ctx, &awsses.VerifyEmailIdentityInput{
		EmailAddress: aws.String(email),
	}); err != nil {
		return fmt.Errorf("simulith verify email identity: %w", err)
	}

	simList, err := env.sim.ListIdentities(env.ctx, &awsses.ListIdentitiesInput{
		IdentityType: types.IdentityTypeEmailAddress,
	})
	if err != nil {
		return fmt.Errorf("simulith list identities: %w", err)
	}
	if !containsString(simList.Identities, email) {
		return fmt.Errorf("simulith: identity %q not in list", email)
	}

	simAttrs, err := env.sim.GetIdentityVerificationAttributes(env.ctx, &awsses.GetIdentityVerificationAttributesInput{
		Identities: []string{email},
	})
	if err != nil {
		return fmt.Errorf("simulith get identity verification attributes: %w", err)
	}
	if attr, ok := simAttrs.VerificationAttributes[email]; !ok || attr.VerificationStatus != types.VerificationStatusSuccess {
		return fmt.Errorf("simulith: expected Success verification for %q", email)
	}

	createTmpl := &awsses.CreateTemplateInput{
		Template: &types.Template{
			TemplateName: aws.String(tmplName),
			SubjectPart:  aws.String("Your code {{code}}"),
			TextPart:     aws.String("Code: {{code}}"),
			HtmlPart:     aws.String("<p>{{code}}</p>"),
		},
	}
	if _, err := env.sim.CreateTemplate(env.ctx, createTmpl); err != nil {
		return fmt.Errorf("simulith create template: %w", err)
	}

	simGet, err := env.sim.GetTemplate(env.ctx, &awsses.GetTemplateInput{
		TemplateName: aws.String(tmplName),
	})
	if err != nil {
		return fmt.Errorf("simulith get template: %w", err)
	}
	if aws.ToString(simGet.Template.TemplateName) != tmplName {
		return fmt.Errorf("simulith: template name mismatch")
	}

	if _, err := env.sim.DeleteTemplate(env.ctx, &awsses.DeleteTemplateInput{
		TemplateName: aws.String(tmplName),
	}); err != nil {
		return fmt.Errorf("simulith delete template: %w", err)
	}
	if _, err := env.sim.DeleteIdentity(env.ctx, &awsses.DeleteIdentityInput{
		Identity: aws.String(email),
	}); err != nil {
		return fmt.Errorf("simulith delete identity: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.VerifyEmailIdentity(env.ctx, &awsses.VerifyEmailIdentityInput{
		EmailAddress: aws.String(email),
	}); err != nil {
		return fmt.Errorf("aws verify email identity: %w", err)
	}
	env.registerAWSEmail(email)

	awsList, err := env.aws.ListIdentities(env.ctx, &awsses.ListIdentitiesInput{
		IdentityType: types.IdentityTypeEmailAddress,
	})
	if err != nil {
		return fmt.Errorf("aws list identities: %w", err)
	}
	if !containsString(awsList.Identities, email) {
		return fmt.Errorf("aws: identity %q not in list", email)
	}

	if _, err := env.aws.CreateTemplate(env.ctx, createTmpl); err != nil {
		return fmt.Errorf("aws create template: %w", err)
	}
	env.registerAWSTemplate(tmplName)

	awsGet, err := env.aws.GetTemplate(env.ctx, &awsses.GetTemplateInput{
		TemplateName: aws.String(tmplName),
	})
	if err != nil {
		return fmt.Errorf("aws get template: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	if _, err := env.aws.DeleteTemplate(env.ctx, &awsses.DeleteTemplateInput{
		TemplateName: aws.String(tmplName),
	}); err != nil {
		return fmt.Errorf("aws delete template: %w", err)
	}
	env.untrackAWSTemplate(tmplName)

	if _, err := env.aws.DeleteIdentity(env.ctx, &awsses.DeleteIdentityInput{
		Identity: aws.String(email),
	}); err != nil {
		return fmt.Errorf("aws delete identity: %w", err)
	}
	env.untrackAWSEmail(email)
	return nil
}

func scenarioSendTemplatedEmail(env *env) error {
	email := env.email("sender")
	tmplName := env.templateName("send")
	defer env.cleanupAWSEmail(email)
	defer env.cleanupAWSTemplate(tmplName)

	if _, err := env.sim.VerifyEmailIdentity(env.ctx, &awsses.VerifyEmailIdentityInput{
		EmailAddress: aws.String(email),
	}); err != nil {
		return fmt.Errorf("simulith verify email identity: %w", err)
	}
	if _, err := env.sim.CreateTemplate(env.ctx, &awsses.CreateTemplateInput{
		Template: &types.Template{
			TemplateName: aws.String(tmplName),
			SubjectPart:  aws.String("OTP {{code}}"),
			TextPart:     aws.String("{{code}}"),
			HtmlPart:     aws.String("<b>{{code}}</b>"),
		},
	}); err != nil {
		return fmt.Errorf("simulith create template: %w", err)
	}

	simSend, err := env.sim.SendTemplatedEmail(env.ctx, &awsses.SendTemplatedEmailInput{
		Source: aws.String(email),
		Destination: &types.Destination{
			ToAddresses: []string{"user@example.com"},
		},
		Template:     aws.String(tmplName),
		TemplateData: aws.String(`{"code":"123456"}`),
	})
	if err != nil {
		return fmt.Errorf("simulith send templated email: %w", err)
	}
	if aws.ToString(simSend.MessageId) == "" {
		return fmt.Errorf("simulith: empty MessageId")
	}

	if _, err := env.sim.DeleteTemplate(env.ctx, &awsses.DeleteTemplateInput{
		TemplateName: aws.String(tmplName),
	}); err != nil {
		return fmt.Errorf("simulith delete template: %w", err)
	}
	if _, err := env.sim.DeleteIdentity(env.ctx, &awsses.DeleteIdentityInput{
		Identity: aws.String(email),
	}); err != nil {
		return fmt.Errorf("simulith delete identity: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	// AWS SES sandbox: SendTemplatedEmail needs verified identities.
	// Parity path covers template CRUD only; send remains Simulith smoke.
	if _, err := env.aws.CreateTemplate(env.ctx, &awsses.CreateTemplateInput{
		Template: &types.Template{
			TemplateName: aws.String(tmplName),
			SubjectPart:  aws.String("OTP {{code}}"),
			TextPart:     aws.String("{{code}}"),
			HtmlPart:     aws.String("<b>{{code}}</b>"),
		},
	}); err != nil {
		return fmt.Errorf("aws create template: %w", err)
	}
	env.registerAWSTemplate(tmplName)
	if _, err := env.aws.DeleteTemplate(env.ctx, &awsses.DeleteTemplateInput{
		TemplateName: aws.String(tmplName),
	}); err != nil {
		return fmt.Errorf("aws delete template: %w", err)
	}
	env.untrackAWSTemplate(tmplName)
	return nil
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func (env *env) cleanupAWSEmail(email string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || email == "" {
		return
	}
	_, err := env.aws.DeleteIdentity(env.ctx, &awsses.DeleteIdentityInput{Identity: aws.String(email)})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			env.untrackAWSEmail(email)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS identity %q: %v\n", email, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, email)
		}
		return
	}
	env.untrackAWSEmail(email)
}

func (env *env) cleanupAWSTemplate(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || name == "" {
		return
	}
	_, err := env.aws.DeleteTemplate(env.ctx, &awsses.DeleteTemplateInput{TemplateName: aws.String(name)})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") ||
			strings.Contains(strings.ToLower(err.Error()), "does not exist") {
			env.untrackAWSTemplate(name)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS template %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, name)
		}
		return
	}
	env.untrackAWSTemplate(name)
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
	ok, diff, detail := compare.EqualSESWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
