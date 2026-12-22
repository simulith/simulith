package acm

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsacm "github.com/aws/aws-sdk-go-v2/service/acm"
	"github.com/aws/aws-sdk-go-v2/service/acm/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "certificate-request-describe-list", run: scenarioCertificateRequestDescribeList},
	{name: "certificate-client-token-idempotency", run: scenarioCertificateClientTokenIdempotency},
	{name: "certificate-tags-delete", run: scenarioCertificateTagsDelete},
}

func requestCertificateInput(domain, clientToken string, sans []string) *awsacm.RequestCertificateInput {
	in := &awsacm.RequestCertificateInput{
		DomainName:       aws.String(domain),
		ValidationMethod: types.ValidationMethodDns,
	}
	if len(sans) > 0 {
		in.SubjectAlternativeNames = sans
	}
	if clientToken != "" {
		in.IdempotencyToken = aws.String(clientToken)
	}
	return in
}

func scenarioCertificateRequestDescribeList(env *env) error {
	domain := env.domainName("lifecycle")
	createIn := requestCertificateInput(domain, "", nil)
	defer env.cleanupAWSCert("")

	simCreate, err := env.sim.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith request certificate: %w", err)
	}
	simARN := aws.ToString(simCreate.CertificateArn)
	if simARN == "" {
		return fmt.Errorf("simulith: missing certificate arn")
	}

	simDescribe, err := env.sim.DescribeCertificate(env.ctx, &awsacm.DescribeCertificateInput{
		CertificateArn: aws.String(simARN),
	})
	if err != nil {
		return fmt.Errorf("simulith describe certificate: %w", err)
	}
	if simDescribe.Certificate == nil {
		return fmt.Errorf("simulith: missing certificate in describe response")
	}
	if got := aws.ToString(simDescribe.Certificate.DomainName); got != domain {
		return fmt.Errorf("simulith describe: domain %q != %q", got, domain)
	}
	if got := string(simDescribe.Certificate.Status); got != string(types.CertificateStatusIssued) {
		return fmt.Errorf("simulith describe: expected ISSUED, got %s", got)
	}

	simList, err := env.sim.ListCertificates(env.ctx, &awsacm.ListCertificatesInput{
		CertificateStatuses: []types.CertificateStatus{types.CertificateStatusIssued},
	})
	if err != nil {
		return fmt.Errorf("simulith list certificates: %w", err)
	}
	if !certInList(simList.CertificateSummaryList, domain) {
		return fmt.Errorf("simulith: domain %q not found in ListCertificates", domain)
	}

	if env.skipAWS {
		return nil
	}

	awsCreate, err := env.aws.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws request certificate: %w", err)
	}
	awsARN := aws.ToString(awsCreate.CertificateArn)
	if awsARN == "" {
		return fmt.Errorf("aws: missing certificate arn")
	}
	env.registerAWSCert(awsARN)

	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	awsDescribe, err := env.aws.DescribeCertificate(env.ctx, &awsacm.DescribeCertificateInput{
		CertificateArn: aws.String(awsARN),
	})
	if err != nil {
		return fmt.Errorf("aws describe certificate: %w", err)
	}
	if err := compareOutputs(awsDescribe, simDescribe); err != nil {
		return err
	}

	awsList, err := env.aws.ListCertificates(env.ctx, &awsacm.ListCertificatesInput{})
	if err != nil {
		return fmt.Errorf("aws list certificates: %w", err)
	}
	if !certInList(awsList.CertificateSummaryList, domain) {
		return fmt.Errorf("aws: domain %q not found in ListCertificates", domain)
	}

	if err := cleanupAWSCert(env, awsARN); err != nil {
		return err
	}
	env.untrackAWSCert(awsARN)
	return nil
}

func scenarioCertificateClientTokenIdempotency(env *env) error {
	domain := env.domainName("idem")
	token := env.clientToken("idem")
	createIn := requestCertificateInput(domain, token, nil)
	defer env.cleanupAWSCert("")

	simFirst, err := env.sim.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith request certificate (first): %w", err)
	}
	simSecond, err := env.sim.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith request certificate (second): %w", err)
	}
	if aws.ToString(simFirst.CertificateArn) != aws.ToString(simSecond.CertificateArn) {
		return fmt.Errorf("simulith: client token idempotency failed")
	}

	if env.skipAWS {
		return nil
	}

	awsFirst, err := env.aws.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws request certificate (first): %w", err)
	}
	awsSecond, err := env.aws.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws request certificate (second): %w", err)
	}
	awsARN := aws.ToString(awsFirst.CertificateArn)
	if awsARN == "" {
		return fmt.Errorf("aws: missing certificate arn")
	}
	if awsARN != aws.ToString(awsSecond.CertificateArn) {
		return fmt.Errorf("aws: client token idempotency failed")
	}
	env.registerAWSCert(awsARN)

	if err := compareOutputs(awsFirst, simFirst); err != nil {
		return err
	}

	if err := cleanupAWSCert(env, awsARN); err != nil {
		return err
	}
	env.untrackAWSCert(awsARN)
	return nil
}

func scenarioCertificateTagsDelete(env *env) error {
	domain := env.domainName("tags-delete")
	createIn := requestCertificateInput(domain, "", nil)
	defer env.cleanupAWSCert("")

	simCreate, err := env.sim.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith request certificate: %w", err)
	}
	simARN := aws.ToString(simCreate.CertificateArn)
	if simARN == "" {
		return fmt.Errorf("simulith: missing certificate arn")
	}

	simTags, err := env.sim.ListTagsForCertificate(env.ctx, &awsacm.ListTagsForCertificateInput{
		CertificateArn: aws.String(simARN),
	})
	if err != nil {
		return fmt.Errorf("simulith list tags for certificate: %w", err)
	}
	if len(simTags.Tags) != 0 {
		return fmt.Errorf("simulith: expected no tags on a fresh certificate, got %d", len(simTags.Tags))
	}

	if _, err := env.sim.DeleteCertificate(env.ctx, &awsacm.DeleteCertificateInput{
		CertificateArn: aws.String(simARN),
	}); err != nil {
		return fmt.Errorf("simulith delete certificate: %w", err)
	}
	if err := assertCertGone(env.ctx, env.sim, simARN, "simulith"); err != nil {
		return err
	}

	if env.skipAWS {
		return nil
	}

	awsCreate, err := env.aws.RequestCertificate(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws request certificate: %w", err)
	}
	awsARN := aws.ToString(awsCreate.CertificateArn)
	if awsARN == "" {
		return fmt.Errorf("aws: missing certificate arn")
	}
	env.registerAWSCert(awsARN)

	awsTags, err := env.aws.ListTagsForCertificate(env.ctx, &awsacm.ListTagsForCertificateInput{
		CertificateArn: aws.String(awsARN),
	})
	if err != nil {
		return fmt.Errorf("aws list tags for certificate: %w", err)
	}
	if err := compareOutputs(awsTags, simTags); err != nil {
		return err
	}

	if err := cleanupAWSCert(env, awsARN); err != nil {
		return err
	}
	env.untrackAWSCert(awsARN)
	return assertCertGone(env.ctx, env.aws, awsARN, "aws")
}

func assertCertGone(ctx context.Context, client *awsacm.Client, arn, side string) error {
	_, err := client.DescribeCertificate(ctx, &awsacm.DescribeCertificateInput{
		CertificateArn: aws.String(arn),
	})
	if err == nil {
		return fmt.Errorf("%s: expected certificate not found after delete", side)
	}
	var notFound *types.ResourceNotFoundException
	if !errors.As(err, &notFound) {
		return fmt.Errorf("%s describe after delete: %w", side, err)
	}
	return nil
}

func certInList(list []types.CertificateSummary, domain string) bool {
	for _, item := range list {
		if aws.ToString(item.DomainName) == domain {
			return true
		}
	}
	return false
}

func (env *env) cleanupAWSCert(arn string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	if arn == "" && len(env.awsCerts) > 0 {
		arn = env.awsCerts[len(env.awsCerts)-1]
	}
	if arn == "" {
		return
	}
	if err := cleanupAWSCert(env, arn); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS ACM certificate %q: %v\n", arn, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, arn)
		}
		return
	}
	env.untrackAWSCert(arn)
}

func cleanupAWSCert(env *env, arn string) error {
	if env.skipAWS || env.aws == nil || arn == "" {
		return nil
	}
	_, err := env.aws.DeleteCertificate(env.ctx, &awsacm.DeleteCertificateInput{
		CertificateArn: aws.String(arn),
	})
	if err != nil {
		var notFound *types.ResourceNotFoundException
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
	ok, diff, detail := compare.EqualACMWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
