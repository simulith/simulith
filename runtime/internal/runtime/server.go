package runtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/simulith/simulith/runtime/internal/admin"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol"
	"github.com/simulith/simulith/runtime/internal/services/acm"
	"github.com/simulith/simulith/runtime/internal/services/apigateway"
	"github.com/simulith/simulith/runtime/internal/services/cloudfront"
	"github.com/simulith/simulith/runtime/internal/services/cloudformation"
	"github.com/simulith/simulith/runtime/internal/services/cloudwatch"
	"github.com/simulith/simulith/runtime/internal/services/monitoring"
	"github.com/simulith/simulith/runtime/internal/services/cognito"
	"github.com/simulith/simulith/runtime/internal/services/costexplorer"
	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/services/autoscaling"
	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/services/eventbridge"
	"github.com/simulith/simulith/runtime/internal/services/schemas"
	"github.com/simulith/simulith/runtime/internal/services/iam"
	"github.com/simulith/simulith/runtime/internal/services/kms"
	"github.com/simulith/simulith/runtime/internal/services/lambda"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/services/route53"
	"github.com/simulith/simulith/runtime/internal/services/s3"
	"github.com/simulith/simulith/runtime/internal/services/secretsmanager"
	"github.com/simulith/simulith/runtime/internal/services/ses"
	"github.com/simulith/simulith/runtime/internal/services/sns"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/services/ssm"
	"github.com/simulith/simulith/runtime/internal/state"
)

// Run starts the Simulith local AWS-compatible HTTP runtime.
func Run(cfg config.Runtime) error {
	addr := cfg.ListenAddr()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	mux := http.NewServeMux()
	closeRoutes, err := RegisterRoutes(mux, cfg, logger)
	if err != nil {
		return err
	}
	defer closeRoutes()

	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("simulith runtime starting", "addr", addr, "services", []string{"dynamodb", "sqs", "ssm", "s3", "lambda", "apigateway", "secretsmanager", "cognito-idp", "ses", "ec2", "rds", "iam", "cloudformation", "events", "schemas", "logs"})
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("simulith runtime failed to start", "addr", addr, "error", err)
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)

	select {
	case err := <-errCh:
		return err
	case sig := <-stop:
		logger.Info("simulith runtime shutting down", "signal", sig.String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return server.Shutdown(ctx)
}

// RegisterRoutes attaches Simulith HTTP handlers to mux.
// The returned cleanup function closes the state store and should run on shutdown.
func RegisterRoutes(mux *http.ServeMux, cfg config.Runtime, logger *slog.Logger) (func(), error) {
	mux.HandleFunc("/health", HealthHandler)

	store, err := state.OpenSQLite(cfg.State)
	if err != nil {
		return nil, err
	}

	ddb := dynamodb.NewHandler(store, cfg.Auth.Region)
	sqsHandler := sqs.NewHandler(store, cfg.Auth.Region, "")
	ssmHandler := ssm.NewHandler(store, store, cfg.Auth.Region, "")
	secretsManagerHandler := secretsmanager.NewHandler(store, cfg.Auth.Region, "")
	kmsHandler := kms.NewHandler(store, cfg.Auth.Region, "")
	acmHandler := acm.NewHandler(store, cfg.Auth.Region, "")
	cloudfrontHandler := cloudfront.NewHandler(store, store, cfg.Auth.Region, "")
	route53Handler := route53.NewHandler(store, cfg.Auth.Region, "")
	secretsManagerHandler.KMS = store
	cognitoHandler := cognito.NewHandler(store, cfg.Auth.Region, "")
	sesHandler := ses.NewHandler(store, cfg.Auth.Region, "")
	ec2Handler := ec2.NewHandler(store, cfg.Auth.Region, "", nil)
	asgHandler := autoscaling.NewHandler(store, cfg.Auth.Region, "", ec2Handler)
	iamHandler := iam.NewHandler(store, cfg.Auth.Region, "")
	cloudWatchHandler := cloudwatch.NewHandler(store, cfg.Auth.Region, "")
	snsHandler := sns.NewHandler(store, cfg.Auth.Region, "")
	snsHandler.SQS = store
	monitoringHandler := monitoring.NewHandler(store, cfg.Auth.Region, "")
	monitoringHandler.SNS = snsHandler
	cfnHandler := cloudformation.NewHandler(store, cloudformation.HandlerDeps{
		IAM:        store,
		Lambda:     store,
		APIGW:      store,
		Events:     store,
		S3:         store,
		Logs:       store,
		DynamoDB:   store,
		EC2:        store,
		ASG:        asgHandler,
	}, cfg.Auth.Region, "")
	rdsHandler := rds.NewHandler(store, cfg.Auth.Region, "", nil)
	schemasHandler := schemas.NewHandler(logger, cfg.Auth, store, store)
	_ = schemasHandler.Schemas.EnsureManagedRegistry(context.Background(),
		"arn:aws:schemas:"+cfg.Auth.Region+":000000000000:registry/"+state.ManagedSchemasRegistryName,
		time.Now().UTC().Format(time.RFC3339),
	)
	eventBridgeHandler := eventbridge.NewHandler(store, cfg.Auth.Region, "")
	eventBridgeHandler.Logger = logger
	eventBridgeHandler.SchemaDiscovery = schemasHandler
	s3Handler := s3.NewHandler(logger, cfg.Auth, store)
	if err := s3Handler.EnsureLayout(context.Background()); err != nil {
		_ = store.Close()
		return nil, err
	}
	lambdaHandler := lambda.NewHandler(logger, cfg.Auth, store, cfg.Host, cfg.Port)
	lambdaHandler.SQS = store
	lambdaHandler.DynamoDB = store
	s3Handler.Lambda = lambda.S3Invoker{Handler: lambdaHandler}
	s3Handler.SNS = sns.S3Notifier{Handler: snsHandler}
	if err := lambdaHandler.Store.EnsureLambdaLayout(context.Background()); err != nil {
		_ = store.Close()
		return nil, err
	}
	eventBridgeHandler.Lambda = lambda.EventsInvoker{Handler: lambdaHandler}
	snsHandler.Lambda = lambda.SNSInvoker{Handler: lambdaHandler}
	cognitoHandler.Lambda = lambda.CognitoInvoker{Handler: lambdaHandler}
	apigatewayHandler := apigateway.NewHandler(logger, cfg.Auth, store)
	apigatewayHandler.Lambda = lambda.GatewayInvoker{Handler: lambdaHandler}
	cfnHandler.Engine.LambdaInvoke = lambda.CFNInvoker{Handler: lambdaHandler}
	cfnHandler.SetResponseBaseURL("http://" + cfg.ListenAddr())
	mux.HandleFunc("/_simulith/cloudformation/response", cfnHandler.ServeCfnResponse)
	mux.HandleFunc("/v1/ssm/data-channel/", ssmHandler.ServeDataChannel)
	pollerCtx, stopPoller := context.WithCancel(context.Background())
	stopESM := lambdaHandler.StartESMPoller(pollerCtx, store, logger)
	stopSchedule := eventBridgeHandler.StartSchedulePoller(pollerCtx, logger)
	awsHandler, err := protocol.NewAWSJSONHandler(logger, cfg.Auth, ddb, sqsHandler, ssmHandler)
	if err != nil {
		stopSchedule()
		stopESM()
		stopPoller()
		_ = store.Close()
		return nil, err
	}
	awsHandler.SecretsManager = secretsManagerHandler
	awsHandler.KMS = kmsHandler
	awsHandler.ACM = acmHandler
	awsHandler.Route53 = route53Handler
	awsHandler.RDS = rdsHandler
	awsHandler.Cognito = cognitoHandler
	awsHandler.EventBridge = eventBridgeHandler
	awsHandler.CloudWatchLogs = cloudWatchHandler
	awsHandler.CostExplorer = costexplorer.NewHandler(store, cfg.Auth.Region)
	queryHandler, err := protocol.NewAWSQueryHandler(logger, cfg.Auth, sqsHandler, sesHandler, ec2Handler, iamHandler)
	if err != nil {
		stopSchedule()
		stopESM()
		stopPoller()
		_ = store.Close()
		return nil, err
	}
	queryHandler.RDS = rdsHandler
	queryHandler.CFN = cfnHandler
	queryHandler.Monitoring = monitoringHandler
	queryHandler.SNS = snsHandler
	queryHandler.Autoscaling = asgHandler
	costMeter := costexplorer.NewMeter(store)
	if err := costexplorer.SyncInventoryForDay(context.Background(), store, time.Now().UTC()); err != nil {
		logger.Warn("cost inventory snapshot", "error", err)
	}
	adminHandler := admin.Register(mux, store, cfg)
	adminHandler.Recorder().SetRecordedHook(func(entry *admin.InspectorRequest) {
		if entry == nil {
			return
		}
		at, err := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if err != nil {
			at = time.Now().UTC()
		}
		costMeter.RecordHTTP(entry.Service, entry.Action, entry.StatusCode, at)
		if entry.StatusCode >= 200 && entry.StatusCode < 400 &&
			strings.EqualFold(entry.Service, "lambda") &&
			strings.Contains(strings.ToLower(entry.Action), "invoke") {
			mem := lambdaDefaultMemoryMBFromStore(context.Background(), store, entry.Path)
			costMeter.RecordLambdaGBSecond(mem, entry.DurationMs, at)
		}
	})
	muxHandler := protocol.NewAWSMultiplexHandler(awsHandler, queryHandler)
	rootHandler := protocol.NewRootHandler(cognitoHandler, cloudfrontHandler, route53Handler, schemasHandler, s3Handler, lambdaHandler, apigatewayHandler, muxHandler)
	mux.Handle("/", adminHandler.Recorder().Wrap(rootHandler))
	cleanup := func() {
		stopSchedule()
		stopESM()
		stopPoller()
		_ = store.Close()
	}
	return cleanup, nil
}

// HealthHandler reports runtime liveness for orchestrators and local dev.
func HealthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":       "ok",
		"lambdaInvoke": lambda.InvokeRuntimesOnPATH(),
	})
}
