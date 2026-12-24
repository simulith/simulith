# Third-party licenses

Simulith is licensed under the Apache License 2.0 (see [LICENSE](LICENSE) and [NOTICE](NOTICE)).
This file lists third-party software that is compiled into the `simulith` binary, bundled into the
Console build, or installed into the Docker image. It was generated from the lockfiles and the
license files of the resolved dependencies; regenerate it when dependencies change.

Dependencies that are only used for development, tests or examples are not listed.

## Go modules linked into `simulith`

Summary: Apache-2.0: 46, BSD-3-Clause: 8, MIT: 3, BSD-2-Clause: 1.

| Module | Version | License |
| --- | --- | --- |
| `github.com/alexrudd/cognito-srp/v4` | v4.1.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2` | v1.48.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream` | v1.7.20 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/config` | v1.32.19 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/credentials` | v1.19.18 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/feature/ec2/imds` | v1.18.24 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/internal/configsources` | v1.5.12 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/internal/endpoints/v2` | v2.8.12 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/internal/v4a` | v1.4.34 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/acm` | v1.43.5 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/apigateway` | v1.38.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/autoscaling` | v1.82.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/cloudformation` | v1.81.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/cloudfront` | v1.67.5 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/cloudwatch` | v1.51.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs` | v1.87.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider` | v1.67.1 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/dynamodb` | v1.57.5 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/dynamodbstreams` | v1.32.11 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/ec2` | v1.261.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/eventbridge` | v1.48.2 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/iam` | v1.58.1 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding` | v1.13.13 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/internal/checksum` | v1.9.23 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/internal/endpoint-discovery` | v1.12.1 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/internal/presigned-url` | v1.13.30 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/internal/s3shared` | v1.19.31 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/kms` | v1.45.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/lambda` | v1.97.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/rds` | v1.104.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/route53` | v1.65.7 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/s3` | v1.105.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/schemas` | v1.43.10 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/secretsmanager` | v1.44.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/ses` | v1.37.2 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/signin` | v1.1.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/sns` | v1.47.2 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/sqs` | v1.44.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/ssm` | v1.69.0 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/sso` | v1.30.18 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/ssooidc` | v1.36.1 | Apache-2.0 |
| `github.com/aws/aws-sdk-go-v2/service/sts` | v1.42.2 | Apache-2.0 |
| `github.com/aws/smithy-go` | v1.28.9 | Apache-2.0 |
| `github.com/dustin/go-humanize` | v1.0.1 | MIT |
| `github.com/google/uuid` | v1.6.0 | BSD-3-Clause |
| `github.com/gorilla/websocket` | v1.5.3 | BSD-2-Clause |
| `github.com/inconshreveable/mousetrap` | v1.1.0 | Apache-2.0 |
| `github.com/mattn/go-isatty` | v0.0.20 | MIT |
| `github.com/ncruces/go-strftime` | v0.1.9 | MIT |
| `github.com/remyoudompheng/bigfft` | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause |
| `github.com/spf13/cobra` | v1.9.1 | Apache-2.0 |
| `github.com/spf13/pflag` | v1.0.6 | BSD-3-Clause |
| `golang.org/x/crypto` | v0.31.0 | BSD-3-Clause |
| `gopkg.in/yaml.v3` | v3.0.1 | Apache-2.0 |
| `modernc.org/libc` | v1.55.3 | BSD-3-Clause |
| `modernc.org/mathutil` | v1.6.0 | BSD-3-Clause |
| `modernc.org/memory` | v1.8.0 | BSD-3-Clause |
| `modernc.org/sqlite` | v1.34.5 | BSD-3-Clause |

## Console (npm production dependencies bundled by Vite)

Summary: Apache-2.0: 211, MIT: 130, OFL-1.1: 1, ISC: 1, 0BSD: 1.

| Package | Version | License |
| --- | --- | --- |
| `@aws-crypto/sha256-browser` | 5.2.0 | Apache-2.0 |
| `@aws-crypto/sha256-js` | 5.2.0 | Apache-2.0 |
| `@aws-crypto/supports-web-crypto` | 5.2.0 | Apache-2.0 |
| `@aws-crypto/util` | 5.2.0 | Apache-2.0 |
| `@aws-sdk/checksums` | 3.1000.14 | Apache-2.0 |
| `@aws-sdk/client-acm` | 3.1108.0 | Apache-2.0 |
| `@aws-sdk/client-api-gateway` | 3.1091.0 | Apache-2.0 |
| `@aws-sdk/client-apigatewayv2` | 3.1129.0 | Apache-2.0 |
| `@aws-sdk/client-cloudformation` | 3.1127.0 | Apache-2.0 |
| `@aws-sdk/client-cloudfront` | 3.1109.0 | Apache-2.0 |
| `@aws-sdk/client-cloudwatch` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/client-cloudwatch-logs` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.5.2 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.5.2 | Apache-2.0 |
| `@aws-sdk/client-cognito-identity-provider` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.4.16 | Apache-2.0 |
| `@aws-sdk/client-dynamodb` | 3.1073.0 | Apache-2.0 |
| `@aws-sdk/client-dynamodb-streams` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.5.2 | Apache-2.0 |
| `@aws-sdk/client-ec2` | 3.1103.0 | Apache-2.0 |
| `@aws-sdk/client-eventbridge` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/middleware-sdk-s3` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/signature-v4-multi-region` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.4.16 | Apache-2.0 |
| `@aws-sdk/client-iam` | 3.1106.0 | Apache-2.0 |
| `@aws-sdk/client-kms` | 3.1106.0 | Apache-2.0 |
| `@aws-sdk/client-lambda` | 3.1103.0 | Apache-2.0 |
| `@aws-sdk/client-route-53` | 3.1107.0 | Apache-2.0 |
| `@aws-sdk/client-s3` | 3.1081.0 | Apache-2.0 |
| `@aws-sdk/client-secrets-manager` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.4.12 | Apache-2.0 |
| `@aws-sdk/client-ses` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.4.16 | Apache-2.0 |
| `@aws-sdk/client-sns` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.5.2 | Apache-2.0 |
| `@aws-sdk/client-sqs` | 3.1068.0 | Apache-2.0 |
| `@aws-sdk/client-ssm` | 3.1068.0 | Apache-2.0 |
| `@aws-sdk/client-sso` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@smithy/util-utf8` | 4.4.12 | Apache-2.0 |
| `@aws-sdk/core` | 3.978.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.972.71 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.972.73 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.973.16 | Apache-2.0 |
| `@aws-sdk/credential-provider-login` | 3.972.78 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.972.83 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.972.71 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.973.15 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.972.77 | Apache-2.0 |
| `@aws-sdk/dynamodb-codec` | 3.973.22 | Apache-2.0 |
| `@aws-sdk/endpoint-cache` | 3.972.8 | Apache-2.0 |
| `@aws-sdk/middleware-endpoint-discovery` | 3.972.19 | Apache-2.0 |
| `@aws-sdk/middleware-host-header` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/middleware-logger` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/middleware-recursion-detection` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/middleware-sdk-api-gateway` | 3.972.24 | Apache-2.0 |
| `@aws-sdk/middleware-sdk-ec2` | 3.972.55 | Apache-2.0 |
| `@aws-sdk/middleware-sdk-route53` | 3.972.23 | Apache-2.0 |
| `@aws-sdk/middleware-sdk-s3` | 3.972.60 | Apache-2.0 |
| `@aws-sdk/middleware-sdk-sqs` | 3.972.30 | Apache-2.0 |
| `@aws-sdk/middleware-user-agent` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.997.45 | Apache-2.0 |
| `@aws-sdk/region-config-resolver` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/signature-v4-multi-region` | 3.996.46 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.1129.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.974.5 | Apache-2.0 |
| `@aws-sdk/util-arn-parser` | 3.723.0 | Apache-2.0 |
| `@aws-sdk/util-dynamodb` | 3.996.5 | Apache-2.0 |
| `@aws-sdk/util-endpoints` | 3.743.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/util-locate-window` | 3.965.7 | Apache-2.0 |
| `@aws-sdk/util-user-agent-browser` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/util-user-agent-node` | 3.758.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/xml-builder` | 3.972.40 | Apache-2.0 |
| `@aws/lambda-invoke-store` | 0.3.0 | Apache-2.0 |
| `@floating-ui/core` | 1.8.0 | MIT |
| `@floating-ui/dom` | 1.8.0 | MIT |
| `@floating-ui/react-dom` | 2.1.9 | MIT |
| `@floating-ui/utils` | 0.2.12 | MIT |
| `@fontsource/geist-sans` | 5.3.0 | OFL-1.1 |
| `@radix-ui/number` | 1.1.1 | MIT |
| `@radix-ui/primitive` | 1.1.7 | MIT |
| `@radix-ui/react-arrow` | 1.1.15 | MIT |
| `@radix-ui/react-collection` | 1.1.7 | MIT |
| `@radix-ui/react-compose-refs` | 1.1.2 | MIT |
| `@radix-ui/react-context` | 1.1.2 | MIT |
| `@radix-ui/react-primitive` | 2.1.3 | MIT |
| `@radix-ui/react-slot` | 1.2.3 | MIT |
| `@radix-ui/react-compose-refs` | 1.1.5 | MIT |
| `@radix-ui/react-context` | 1.2.2 | MIT |
| `@radix-ui/react-dialog` | 1.1.23 | MIT |
| `@radix-ui/react-direction` | 1.1.1 | MIT |
| `@radix-ui/react-dismissable-layer` | 1.1.19 | MIT |
| `@radix-ui/react-dropdown-menu` | 2.1.16 | MIT |
| `@radix-ui/primitive` | 1.1.3 | MIT |
| `@radix-ui/react-compose-refs` | 1.1.2 | MIT |
| `@radix-ui/react-context` | 1.1.2 | MIT |
| `@radix-ui/react-id` | 1.1.1 | MIT |
| `@radix-ui/react-primitive` | 2.1.3 | MIT |
| `@radix-ui/react-slot` | 1.2.3 | MIT |
| `@radix-ui/react-use-controllable-state` | 1.2.2 | MIT |
| `@radix-ui/react-use-effect-event` | 0.0.2 | MIT |
| `@radix-ui/react-use-layout-effect` | 1.1.1 | MIT |
| `@radix-ui/react-focus-guards` | 1.1.6 | MIT |
| `@radix-ui/react-focus-scope` | 1.1.16 | MIT |
| `@radix-ui/react-id` | 1.1.4 | MIT |
| `@radix-ui/react-menu` | 2.1.16 | MIT |
| `@radix-ui/primitive` | 1.1.3 | MIT |
| `@radix-ui/react-arrow` | 1.1.7 | MIT |
| `@radix-ui/react-compose-refs` | 1.1.2 | MIT |
| `@radix-ui/react-context` | 1.1.2 | MIT |
| `@radix-ui/react-dismissable-layer` | 1.1.11 | MIT |
| `@radix-ui/react-focus-guards` | 1.1.3 | MIT |
| `@radix-ui/react-focus-scope` | 1.1.7 | MIT |
| `@radix-ui/react-id` | 1.1.1 | MIT |
| `@radix-ui/react-popper` | 1.2.8 | MIT |
| `@radix-ui/react-portal` | 1.1.9 | MIT |
| `@radix-ui/react-presence` | 1.1.5 | MIT |
| `@radix-ui/react-primitive` | 2.1.3 | MIT |
| `@radix-ui/react-slot` | 1.2.3 | MIT |
| `@radix-ui/react-use-callback-ref` | 1.1.1 | MIT |
| `@radix-ui/react-use-layout-effect` | 1.1.1 | MIT |
| `@radix-ui/react-use-rect` | 1.1.1 | MIT |
| `@radix-ui/react-use-size` | 1.1.1 | MIT |
| `@radix-ui/rect` | 1.1.1 | MIT |
| `@radix-ui/react-popper` | 1.3.7 | MIT |
| `@radix-ui/react-portal` | 1.1.17 | MIT |
| `@radix-ui/react-presence` | 1.1.10 | MIT |
| `@radix-ui/react-primitive` | 2.1.10 | MIT |
| `@radix-ui/react-roving-focus` | 1.1.11 | MIT |
| `@radix-ui/primitive` | 1.1.3 | MIT |
| `@radix-ui/react-compose-refs` | 1.1.2 | MIT |
| `@radix-ui/react-context` | 1.1.2 | MIT |
| `@radix-ui/react-id` | 1.1.1 | MIT |
| `@radix-ui/react-primitive` | 2.1.3 | MIT |
| `@radix-ui/react-slot` | 1.2.3 | MIT |
| `@radix-ui/react-use-callback-ref` | 1.1.1 | MIT |
| `@radix-ui/react-use-controllable-state` | 1.2.2 | MIT |
| `@radix-ui/react-use-effect-event` | 0.0.2 | MIT |
| `@radix-ui/react-use-layout-effect` | 1.1.1 | MIT |
| `@radix-ui/react-select` | 2.2.6 | MIT |
| `@radix-ui/primitive` | 1.1.3 | MIT |
| `@radix-ui/react-arrow` | 1.1.7 | MIT |
| `@radix-ui/react-compose-refs` | 1.1.2 | MIT |
| `@radix-ui/react-context` | 1.1.2 | MIT |
| `@radix-ui/react-dismissable-layer` | 1.1.11 | MIT |
| `@radix-ui/react-focus-guards` | 1.1.3 | MIT |
| `@radix-ui/react-focus-scope` | 1.1.7 | MIT |
| `@radix-ui/react-id` | 1.1.1 | MIT |
| `@radix-ui/react-popper` | 1.2.8 | MIT |
| `@radix-ui/react-portal` | 1.1.9 | MIT |
| `@radix-ui/react-primitive` | 2.1.3 | MIT |
| `@radix-ui/react-slot` | 1.2.3 | MIT |
| `@radix-ui/react-use-callback-ref` | 1.1.1 | MIT |
| `@radix-ui/react-use-controllable-state` | 1.2.2 | MIT |
| `@radix-ui/react-use-effect-event` | 0.0.2 | MIT |
| `@radix-ui/react-use-layout-effect` | 1.1.1 | MIT |
| `@radix-ui/react-use-rect` | 1.1.1 | MIT |
| `@radix-ui/react-use-size` | 1.1.1 | MIT |
| `@radix-ui/react-visually-hidden` | 1.2.3 | MIT |
| `@radix-ui/rect` | 1.1.1 | MIT |
| `@radix-ui/react-slot` | 1.3.3 | MIT |
| `@radix-ui/react-tooltip` | 1.2.16 | MIT |
| `@radix-ui/react-use-callback-ref` | 1.1.4 | MIT |
| `@radix-ui/react-use-controllable-state` | 1.2.6 | MIT |
| `@radix-ui/react-use-effect-event` | 0.0.5 | MIT |
| `@radix-ui/react-use-escape-keydown` | 1.1.1 | MIT |
| `@radix-ui/react-use-callback-ref` | 1.1.1 | MIT |
| `@radix-ui/react-use-layout-effect` | 1.1.4 | MIT |
| `@radix-ui/react-use-previous` | 1.1.1 | MIT |
| `@radix-ui/react-use-rect` | 1.1.4 | MIT |
| `@radix-ui/react-use-size` | 1.1.4 | MIT |
| `@radix-ui/react-visually-hidden` | 1.2.11 | MIT |
| `@radix-ui/rect` | 1.1.3 | MIT |
| `@smithy/config-resolver` | 4.6.12 | Apache-2.0 |
| `@smithy/core` | 3.33.3 | Apache-2.0 |
| `@smithy/credential-provider-imds` | 4.4.16 | Apache-2.0 |
| `@smithy/eventstream-serde-browser` | 4.5.2 | Apache-2.0 |
| `@smithy/eventstream-serde-config-resolver` | 4.6.2 | Apache-2.0 |
| `@smithy/eventstream-serde-node` | 4.5.2 | Apache-2.0 |
| `@smithy/fetch-http-handler` | 5.8.0 | Apache-2.0 |
| `@smithy/hash-node` | 4.4.12 | Apache-2.0 |
| `@smithy/invalid-dependency` | 4.4.12 | Apache-2.0 |
| `@smithy/is-array-buffer` | 2.2.0 | Apache-2.0 |
| `@smithy/middleware-compression` | 4.6.2 | Apache-2.0 |
| `@smithy/middleware-content-length` | 4.4.12 | Apache-2.0 |
| `@smithy/middleware-endpoint` | 4.6.12 | Apache-2.0 |
| `@smithy/middleware-retry` | 4.7.12 | Apache-2.0 |
| `@smithy/middleware-serde` | 4.4.12 | Apache-2.0 |
| `@smithy/middleware-stack` | 4.4.12 | Apache-2.0 |
| `@smithy/node-config-provider` | 4.5.12 | Apache-2.0 |
| `@smithy/node-http-handler` | 4.12.1 | Apache-2.0 |
| `@smithy/property-provider` | 4.4.12 | Apache-2.0 |
| `@smithy/protocol-http` | 5.5.12 | Apache-2.0 |
| `@smithy/shared-ini-file-loader` | 4.6.12 | Apache-2.0 |
| `@smithy/signature-v4` | 5.6.12 | Apache-2.0 |
| `@smithy/smithy-client` | 4.14.12 | Apache-2.0 |
| `@smithy/types` | 4.18.0 | Apache-2.0 |
| `@smithy/url-parser` | 4.4.12 | Apache-2.0 |
| `@smithy/util-base64` | 4.5.12 | Apache-2.0 |
| `@smithy/util-body-length-browser` | 4.4.12 | Apache-2.0 |
| `@smithy/util-body-length-node` | 4.4.12 | Apache-2.0 |
| `@smithy/util-buffer-from` | 2.2.0 | Apache-2.0 |
| `@smithy/util-config-provider` | 4.4.12 | Apache-2.0 |
| `@smithy/util-defaults-mode-browser` | 4.5.12 | Apache-2.0 |
| `@smithy/util-defaults-mode-node` | 4.4.12 | Apache-2.0 |
| `@smithy/util-endpoints` | 3.6.12 | Apache-2.0 |
| `@smithy/util-middleware` | 4.4.12 | Apache-2.0 |
| `@smithy/util-retry` | 4.5.12 | Apache-2.0 |
| `@smithy/util-stream` | 4.7.12 | Apache-2.0 |
| `@smithy/util-utf8` | 2.3.0 | Apache-2.0 |
| `@smithy/util-waiter` | 4.5.16 | Apache-2.0 |
| `@types/prop-types` | 15.7.15 | MIT |
| `@types/react` | 18.3.31 | MIT |
| `@types/react-dom` | 18.3.7 | MIT |
| `@types/uuid` | 9.0.8 | MIT |
| `aria-hidden` | 1.2.6 | MIT |
| `bowser` | 2.14.1 | MIT |
| `class-variance-authority` | 0.7.1 | Apache-2.0 |
| `clsx` | 2.1.1 | MIT |
| `cookie` | 1.1.1 | MIT |
| `csstype` | 3.2.3 | MIT |
| `detect-node-es` | 1.1.0 | MIT |
| `fast-xml-parser` | 4.4.1 | MIT |
| `fflate` | 0.8.3 | MIT |
| `get-nonce` | 1.0.1 | MIT |
| `js-tokens` | 4.0.0 | MIT |
| `loose-envify` | 1.4.0 | MIT |
| `lucide-react` | 1.48.0 | ISC |
| `mnemonist` | 0.38.3 | MIT |
| `obliterator` | 1.6.1 | MIT |
| `react` | 18.3.1 | MIT |
| `react-dom` | 18.3.1 | MIT |
| `react-remove-scroll` | 2.7.2 | MIT |
| `react-remove-scroll-bar` | 2.3.8 | MIT |
| `react-router` | 7.17.0 | MIT |
| `react-router-dom` | 7.17.0 | MIT |
| `react-style-singleton` | 2.2.3 | MIT |
| `scheduler` | 0.23.2 | MIT |
| `set-cookie-parser` | 2.7.2 | MIT |
| `sonner` | 2.0.8 | MIT |
| `strnum` | 1.1.2 | MIT |
| `tailwind-merge` | 3.7.0 | MIT |
| `tslib` | 2.8.1 | 0BSD |
| `use-callback-ref` | 1.3.3 | MIT |
| `use-sidecar` | 1.1.3 | MIT |
| `uuid` | 9.0.1 | MIT |

## Lambda Node.js modules installed in the Docker image (`runtime/nodejs`)

Summary: Apache-2.0: 67, MIT: 7, 0BSD: 1.

| Package | Version | License |
| --- | --- | --- |
| `@aws-crypto/sha256-browser` | 5.2.0 | Apache-2.0 |
| `@smithy/util-utf8` | 2.3.0 | Apache-2.0 |
| `@aws-crypto/sha256-js` | 5.2.0 | Apache-2.0 |
| `@aws-crypto/supports-web-crypto` | 5.2.0 | Apache-2.0 |
| `@aws-crypto/util` | 5.2.0 | Apache-2.0 |
| `@smithy/util-utf8` | 2.3.0 | Apache-2.0 |
| `@aws-sdk/client-cognito-identity-provider` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/client-dynamodb` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/client-sso` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/core` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-env` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-http` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-ini` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-node` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-process` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-sso` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/credential-provider-web-identity` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/endpoint-cache` | 3.723.0 | Apache-2.0 |
| `@aws-sdk/lib-dynamodb` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/middleware-endpoint-discovery` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/middleware-host-header` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/middleware-logger` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/middleware-recursion-detection` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/middleware-user-agent` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/nested-clients` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/region-config-resolver` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/token-providers` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/types` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/util-dynamodb` | 3.750.0 | Apache-2.0 |
| `@aws-sdk/util-endpoints` | 3.743.0 | Apache-2.0 |
| `@aws-sdk/util-locate-window` | 3.965.10 | Apache-2.0 |
| `@aws-sdk/util-user-agent-browser` | 3.734.0 | Apache-2.0 |
| `@aws-sdk/util-user-agent-node` | 3.750.0 | Apache-2.0 |
| `@smithy/config-resolver` | 4.7.2 | Apache-2.0 |
| `@smithy/core` | 3.33.3 | Apache-2.0 |
| `@smithy/credential-provider-imds` | 4.5.2 | Apache-2.0 |
| `@smithy/fetch-http-handler` | 5.8.0 | Apache-2.0 |
| `@smithy/hash-node` | 4.5.2 | Apache-2.0 |
| `@smithy/invalid-dependency` | 4.5.2 | Apache-2.0 |
| `@smithy/is-array-buffer` | 2.2.0 | Apache-2.0 |
| `@smithy/middleware-content-length` | 4.5.2 | Apache-2.0 |
| `@smithy/middleware-endpoint` | 4.7.2 | Apache-2.0 |
| `@smithy/middleware-retry` | 4.8.2 | Apache-2.0 |
| `@smithy/middleware-serde` | 4.5.2 | Apache-2.0 |
| `@smithy/middleware-stack` | 4.5.2 | Apache-2.0 |
| `@smithy/node-config-provider` | 4.6.2 | Apache-2.0 |
| `@smithy/node-http-handler` | 4.12.1 | Apache-2.0 |
| `@smithy/property-provider` | 4.5.2 | Apache-2.0 |
| `@smithy/protocol-http` | 5.6.2 | Apache-2.0 |
| `@smithy/shared-ini-file-loader` | 4.7.2 | Apache-2.0 |
| `@smithy/signature-v4` | 5.7.3 | Apache-2.0 |
| `@smithy/smithy-client` | 4.15.2 | Apache-2.0 |
| `@smithy/types` | 4.18.0 | Apache-2.0 |
| `@smithy/url-parser` | 4.5.2 | Apache-2.0 |
| `@smithy/util-base64` | 4.6.2 | Apache-2.0 |
| `@smithy/util-body-length-browser` | 4.5.2 | Apache-2.0 |
| `@smithy/util-body-length-node` | 4.5.2 | Apache-2.0 |
| `@smithy/util-buffer-from` | 2.2.0 | Apache-2.0 |
| `@smithy/util-config-provider` | 4.5.2 | Apache-2.0 |
| `@smithy/util-defaults-mode-browser` | 4.6.2 | Apache-2.0 |
| `@smithy/util-defaults-mode-node` | 4.5.2 | Apache-2.0 |
| `@smithy/util-endpoints` | 3.7.2 | Apache-2.0 |
| `@smithy/util-middleware` | 4.5.2 | Apache-2.0 |
| `@smithy/util-retry` | 4.6.2 | Apache-2.0 |
| `@smithy/util-stream` | 4.8.2 | Apache-2.0 |
| `@smithy/util-utf8` | 4.5.2 | Apache-2.0 |
| `@smithy/util-waiter` | 4.6.2 | Apache-2.0 |
| `@types/uuid` | 9.0.8 | MIT |
| `bowser` | 2.14.1 | MIT |
| `fast-xml-parser` | 4.4.1 | MIT |
| `mnemonist` | 0.38.3 | MIT |
| `obliterator` | 1.6.1 | MIT |
| `strnum` | 1.1.2 | MIT |
| `tslib` | 2.8.1 | 0BSD |
| `uuid` | 9.0.1 | MIT |

## License texts

Apache-2.0 components are covered by the text in [LICENSE](LICENSE); their NOTICE content is in [NOTICE](NOTICE).
The texts below are reproduced for the non-Apache components, grouped by identical text.

These packages do not ship a license file in their published npm tarball; they declare the license
shown and belong to upstream projects whose license text appears below (for example Radix Primitives):

- `@radix-ui/number 1.1.1 (MIT)`
- `@radix-ui/react-compose-refs 1.1.2 (MIT)`
- `@radix-ui/react-context 1.1.2 (MIT)`
- `@radix-ui/react-direction 1.1.1 (MIT)`
- `@radix-ui/react-id 1.1.1 (MIT)`
- `@radix-ui/react-use-callback-ref 1.1.1 (MIT)`
- `@radix-ui/react-use-escape-keydown 1.1.1 (MIT)`
- `@radix-ui/react-use-layout-effect 1.1.1 (MIT)`
- `@radix-ui/react-use-previous 1.1.1 (MIT)`
- `@radix-ui/react-use-rect 1.1.1 (MIT)`
- `@radix-ui/react-use-size 1.1.1 (MIT)`
- `@radix-ui/rect 1.1.1 (MIT)`
- `react-remove-scroll-bar 2.3.8 (MIT)`

The non-Apache packages in the `runtime/nodejs` table (MIT and 0BSD) are installed by `npm ci` when the
Docker image is built; their license files ship inside the image under `node_modules/`.

### 1. MIT

Used by: `@floating-ui/core 1.8.0 (npm)`, `@floating-ui/dom 1.8.0 (npm)`, `@floating-ui/react-dom 2.1.9 (npm)`, `@floating-ui/utils 0.2.12 (npm)`

```text
MIT License

Copyright (c) 2021-present Floating UI contributors

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

### 2. MIT

Used by: `@fontsource/geist-sans 5.3.0 (npm)`

```text
Geist Sans and Geist Mono Font
(C) 2023 Vercel, made in collaboration with basement.studio

This Font Software is licensed under the SIL Open Font License, Version 1.1.
This license is available with a FAQ at: http://scripts.sil.org/OFL and copied below

-----------------------------------------------------------
SIL OPEN FONT LICENSE Version 1.1 - 26 February 2007
-----------------------------------------------------------

PREAMBLE
The goals of the Open Font License (OFL) are to stimulate worldwide
development of collaborative font projects, to support the font creation
efforts of academic and linguistic communities, and to provide a free and
open framework in which fonts may be shared and improved in partnership
with others.

The OFL allows the licensed fonts to be used, studied, modified and
redistributed freely as long as they are not sold by themselves. The
fonts, including any derivative works, can be bundled, embedded,
redistributed and/or sold with any software provided that any reserved
names are not used by derivative works. The fonts and derivatives,
however, cannot be released under any other type of license. The
requirement for fonts to remain under this license does not apply
to any document created using the fonts or their derivatives.

DEFINITIONS
"Font Software" refers to the set of files released by the Copyright
Holder(s) under this license and clearly marked as such. This may
include source files, build scripts and documentation.

"Reserved Font Name" refers to any names specified as such after the
copyright statement(s).

"Original Version" refers to the collection of Font Software components as
distributed by the Copyright Holder(s).

"Modified Version" refers to any derivative made by adding to, deleting,
or substituting -- in part or in whole -- any of the components of the
Original Version, by changing formats or by porting the Font Software to a
new environment.

"Author" refers to any designer, engineer, programmer, technical
writer or other person who contributed to the Font Software.

PERMISSION AND CONDITIONS
Permission is hereby granted, free of charge, to any person obtaining
a copy of the Font Software, to use, study, copy, merge, embed, modify,
redistribute, and sell modified and unmodified copies of the Font
Software, subject to the following conditions:

1) Neither the Font Software nor any of its individual components,
in Original or Modified Versions, may be sold by itself.

2) Original or Modified Versions of the Font Software may be bundled,
redistributed and/or sold with any software, provided that each copy
contains the above copyright notice and this license. These can be
included either as stand-alone text files, human-readable headers or
in the appropriate machine-readable metadata fields within text or
binary files as long as those fields can be easily viewed by the user.

3) No Modified Version of the Font Software may use the Reserved Font
Name(s) unless explicit written permission is granted by the corresponding
Copyright Holder. This restriction only applies to the primary font name as
presented to the users.

4) The name(s) of the Copyright Holder(s) or the Author(s) of the Font
Software shall not be used to promote, endorse or advertise any
Modified Version, except to acknowledge the contribution(s) of the
Copyright Holder(s) and the Author(s) or with their explicit written
permission.

5) The Font Software, modified or unmodified, in part or in whole,
must be distributed entirely under this license, and must not be
distributed under any other license. The requirement for fonts to
remain under this license does not apply to any document created
using the Font Software.

TERMINATION
This license becomes null and void if any of the above conditions are
not met.

DISCLAIMER
THE FONT SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO ANY WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT
OF COPYRIGHT, PATENT, TRADEMARK, OR OTHER RIGHT. IN NO EVENT SHALL THE
COPYRIGHT HOLDER BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY,
INCLUDING ANY GENERAL, SPECIAL, INDIRECT, INCIDENTAL, OR CONSEQUENTIAL
DAMAGES, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF THE USE OR INABILITY TO USE THE FONT SOFTWARE OR FROM
OTHER DEALINGS IN THE FONT SOFTWARE.
```

### 3. MIT

Used by: `@radix-ui/primitive 1.1.3 (npm)`, `@radix-ui/primitive 1.1.7 (npm)`, `@radix-ui/react-arrow 1.1.15 (npm)`, `@radix-ui/react-arrow 1.1.7 (npm)`, `@radix-ui/react-collection 1.1.7 (npm)`, `@radix-ui/react-compose-refs 1.1.5 (npm)`, `@radix-ui/react-context 1.2.2 (npm)`, `@radix-ui/react-dialog 1.1.23 (npm)`, `@radix-ui/react-dismissable-layer 1.1.11 (npm)`, `@radix-ui/react-dismissable-layer 1.1.19 (npm)`, `@radix-ui/react-dropdown-menu 2.1.16 (npm)`, `@radix-ui/react-focus-guards 1.1.3 (npm)`, `@radix-ui/react-focus-guards 1.1.6 (npm)`, `@radix-ui/react-focus-scope 1.1.16 (npm)`, `@radix-ui/react-focus-scope 1.1.7 (npm)`, `@radix-ui/react-id 1.1.4 (npm)`, `@radix-ui/react-menu 2.1.16 (npm)`, `@radix-ui/react-popper 1.2.8 (npm)`, `@radix-ui/react-popper 1.3.7 (npm)`, `@radix-ui/react-portal 1.1.17 (npm)`, `@radix-ui/react-portal 1.1.9 (npm)`, `@radix-ui/react-presence 1.1.10 (npm)`, `@radix-ui/react-presence 1.1.5 (npm)`, `@radix-ui/react-primitive 2.1.10 (npm)`, `@radix-ui/react-primitive 2.1.3 (npm)`, `@radix-ui/react-roving-focus 1.1.11 (npm)`, `@radix-ui/react-select 2.2.6 (npm)`, `@radix-ui/react-slot 1.2.3 (npm)`, `@radix-ui/react-slot 1.3.3 (npm)`, `@radix-ui/react-tooltip 1.2.16 (npm)`, `@radix-ui/react-use-callback-ref 1.1.4 (npm)`, `@radix-ui/react-use-controllable-state 1.2.2 (npm)`, `@radix-ui/react-use-controllable-state 1.2.6 (npm)`, `@radix-ui/react-use-effect-event 0.0.2 (npm)`, `@radix-ui/react-use-effect-event 0.0.5 (npm)`, `@radix-ui/react-use-layout-effect 1.1.4 (npm)`, `@radix-ui/react-use-rect 1.1.4 (npm)`, `@radix-ui/react-use-size 1.1.4 (npm)`, `@radix-ui/react-visually-hidden 1.2.11 (npm)`, `@radix-ui/react-visually-hidden 1.2.3 (npm)`, `@radix-ui/rect 1.1.3 (npm)`

```text
MIT License

Copyright (c) 2022 WorkOS

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 4. MIT

Used by: `@types/prop-types 15.7.15 (npm)`, `@types/react 18.3.31 (npm)`, `@types/react-dom 18.3.7 (npm)`, `@types/uuid 9.0.8 (npm)`

```text
MIT License

    Copyright (c) Microsoft Corporation.

    Permission is hereby granted, free of charge, to any person obtaining a copy
    of this software and associated documentation files (the "Software"), to deal
    in the Software without restriction, including without limitation the rights
    to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
    copies of the Software, and to permit persons to whom the Software is
    furnished to do so, subject to the following conditions:

    The above copyright notice and this permission notice shall be included in all
    copies or substantial portions of the Software.

    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
    FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
    AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
    LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
    OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
    SOFTWARE
```

### 5. MIT

Used by: `aria-hidden 1.2.6 (npm)`, `react-remove-scroll 2.7.2 (npm)`, `react-style-singleton 2.2.3 (npm)`, `use-callback-ref 1.3.3 (npm)`, `use-sidecar 1.1.3 (npm)`

```text
MIT License

Copyright (c) 2017 Anton Korzunov

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 6. MIT

Used by: `bowser 2.14.1 (npm)`

```text
Copyright 2015, Dustin Diaz (the "Original Author")
All rights reserved.

MIT License

Permission is hereby granted, free of charge, to any person
obtaining a copy of this software and associated documentation
files (the "Software"), to deal in the Software without
restriction, including without limitation the rights to use,
copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the
Software is furnished to do so, subject to the following
conditions:

The above copyright notice and this permission notice shall be
included in all copies or substantial portions of the Software.

Distributions of all or part of the Software intended to be used
by the recipients as they would use the unmodified Software,
containing modifications that substantially alter, remove, or
disable functionality of the Software, outside of the documented
configuration mechanisms provided by the Software, shall be
modified such that the Original Author's bug reporting email
addresses and urls are either replaced with the contact information
of the parties responsible for the changes, or removed entirely.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES
OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT
HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY,
WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
OTHER DEALINGS IN THE SOFTWARE.

Except where noted, this license applies to any and all software
programs and associated documentation files created by the
Original Author, when distributed with the Software.
```

### 7. MIT

Used by: `clsx 2.1.1 (npm)`

```text
MIT License

Copyright (c) Luke Edwards <luke.edwards05@gmail.com> (lukeed.com)

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

### 8. MIT

Used by: `cookie 1.1.1 (npm)`

```text
(The MIT License)

Copyright (c) 2012-2014 Roman Shtylman <shtylman@gmail.com>
Copyright (c) 2015 Douglas Christopher Wilson <doug@somethingdoug.com>

Permission is hereby granted, free of charge, to any person obtaining
a copy of this software and associated documentation files (the
'Software'), to deal in the Software without restriction, including
without limitation the rights to use, copy, modify, merge, publish,
distribute, sublicense, and/or sell copies of the Software, and to
permit persons to whom the Software is furnished to do so, subject to
the following conditions:

The above copyright notice and this permission notice shall be
included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED 'AS IS', WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY
CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,
TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

### 9. MIT

Used by: `csstype 3.2.3 (npm)`

```text
Copyright (c) 2017-2018 Fredrik Nicol

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 10. MIT

Used by: `detect-node-es 1.1.0 (npm)`

```text
MIT License

Copyright (c) 2017 Ilya Kantor

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 11. MIT

Used by: `fast-xml-parser 4.4.1 (npm)`

```text
MIT License

Copyright (c) 2017 Amit Kumar Gupta

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 12. MIT

Used by: `fflate 0.8.3 (npm)`

```text
MIT License

Copyright (c) 2026 Arjun Barrett

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 13. MIT

Used by: `get-nonce 1.0.1 (npm)`

```text
MIT License

Copyright (c) 2020 Anton Korzunov

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 14. MIT

Used by: `github.com/dustin/go-humanize v1.0.1`

```text
Copyright (c) 2005-2008  Dustin Sallings <dustin@spy.net>

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

<http://www.opensource.org/licenses/mit-license.php>
```

### 15. BSD-3-Clause

Used by: `github.com/google/uuid v1.6.0`

```text
Copyright (c) 2009,2014 Google Inc. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 16. BSD-2-Clause

Used by: `github.com/gorilla/websocket v1.5.3`

```text
Copyright (c) 2013 The Gorilla WebSocket Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

  Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

  Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 17. MIT

Used by: `github.com/mattn/go-isatty v0.0.20`

```text
Copyright (c) Yasuhiro MATSUMOTO <mattn.jp@gmail.com>

MIT License (Expat)

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

### 18. MIT

Used by: `github.com/ncruces/go-strftime v0.1.9`

```text
MIT License

Copyright (c) 2022 Nuno Cruces

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 19. BSD-3-Clause

Used by: `github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec`

```text
Copyright (c) 2012 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 20. BSD-3-Clause

Used by: `github.com/spf13/pflag v1.0.6`

```text
Copyright (c) 2012 Alex Ogier. All rights reserved.
Copyright (c) 2012 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 21. BSD-3-Clause

Used by: `golang.org/x/crypto v0.31.0`

```text
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 22. MIT

Used by: `js-tokens 4.0.0 (npm)`

```text
The MIT License (MIT)

Copyright (c) 2014, 2015, 2016, 2017, 2018 Simon Lydell

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### 23. MIT

Used by: `loose-envify 1.4.0 (npm)`

```text
The MIT License (MIT)

Copyright (c) 2015 Andres Suarez <zertosh@gmail.com>

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### 24. MIT

Used by: `lucide-react 1.48.0 (npm)`

```text
ISC License

Copyright (c) 2026 Lucide Icons and Contributors

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.

---

The following Lucide icons are derived from the Feather project:

airplay, alert-circle, alert-octagon, alert-triangle, aperture, arrow-down-circle, arrow-down-left, arrow-down-right, arrow-down, arrow-left-circle, arrow-left, arrow-right-circle, arrow-right, arrow-up-circle, arrow-up-left, arrow-up-right, arrow-up, at-sign, calendar, cast, check, chevron-down, chevron-left, chevron-right, chevron-up, chevrons-down, chevrons-left, chevrons-right, chevrons-up, circle, clipboard, clock, code, columns, command, compass, corner-down-left, corner-down-right, corner-left-down, corner-left-up, corner-right-down, corner-right-up, corner-up-left, corner-up-right, crosshair, database, divide-circle, divide-square, dollar-sign, download, external-link, feather, frown, hash, headphones, help-circle, info, italic, key, layout, life-buoy, link-2, link, loader, lock, log-in, log-out, maximize, meh, minimize, minimize-2, minus-circle, minus-square, minus, monitor, moon, more-horizontal, more-vertical, move, music, navigation-2, navigation, octagon, pause-circle, percent, plus-circle, plus-square, plus, power, radio, rss, search, server, share, shopping-bag, sidebar, smartphone, smile, square, table-2, tablet, target, terminal, trash-2, trash, triangle, tv, type, upload, x-circle, x-octagon, x-square, x, zoom-in, zoom-out

The MIT License (MIT) (for the icons listed above)

Copyright (c) 2013-present Cole Bemis

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 25. MIT

Used by: `mnemonist 0.38.3 (npm)`

```text
The MIT License (MIT)

Copyright (c) 2016 Guillaume Plique (Yomguithereal)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### 26. BSD-3-Clause

Used by: `modernc.org/libc v1.55.3`

```text
Copyright (c) 2017 The Libc Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the names of the authors nor the names of the
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 27. BSD-3-Clause

Used by: `modernc.org/mathutil v1.6.0`

```text
Copyright (c) 2014 The mathutil Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the names of the authors nor the names of the
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 28. BSD-3-Clause

Used by: `modernc.org/memory v1.8.0`

```text
Copyright (c) 2017 The Memory Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the names of the authors nor the names of the
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 29. BSD-3-Clause

Used by: `modernc.org/sqlite v1.34.5`

```text
Copyright (c) 2017 The Sqlite Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice,
this list of conditions and the following disclaimer in the documentation
and/or other materials provided with the distribution.

3. Neither the name of the copyright holder nor the names of its contributors
may be used to endorse or promote products derived from this software without
specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### 30. MIT

Used by: `obliterator 1.6.1 (npm)`

```text
The MIT License (MIT)

Copyright (c) 2017 Guillaume Plique (Yomguithereal)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### 31. MIT

Used by: `react 18.3.1 (npm)`, `react-dom 18.3.1 (npm)`, `scheduler 0.23.2 (npm)`

```text
MIT License

Copyright (c) Facebook, Inc. and its affiliates.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 32. MIT

Used by: `react-router 7.17.0 (npm)`, `react-router-dom 7.17.0 (npm)`

```text
MIT License

Copyright (c) React Training LLC 2015-2019
Copyright (c) Remix Software Inc. 2020-2021
Copyright (c) Shopify Inc. 2022-2023

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 33. MIT

Used by: `set-cookie-parser 2.7.2 (npm)`

```text
The MIT License (MIT)

Copyright (c) 2015 Nathan Friedly <nathan@nfriedly.com> (http://nfriedly.com/)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

### 34. MIT

Used by: `sonner 2.0.8 (npm)`

```text
MIT License

Copyright (c) 2023 Emil Kowalski

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 35. MIT

Used by: `strnum 1.1.2 (npm)`

```text
MIT License

Copyright (c) 2021 Natural Intelligence

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 36. MIT

Used by: `tailwind-merge 3.7.0 (npm)`

```text
MIT License

Copyright (c) 2021 Dany Castillo

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### 37. ISC/0BSD

Used by: `tslib 2.8.1 (npm)`

```text
Copyright (c) Microsoft Corporation.

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY
AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM
LOSS OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR
OTHER TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR
PERFORMANCE OF THIS SOFTWARE.
```

### 38. MIT

Used by: `uuid 9.0.1 (npm)`

```text
The MIT License (MIT)

Copyright (c) 2010-2020 Robert Kieffer and other contributors

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```
