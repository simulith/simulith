import { Route, Routes } from 'react-router-dom';
import Layout from './components/Layout';
import Dashboard from './pages/Dashboard';
import DynamoDBPage from './pages/DynamoDB';
import SQSPage from './pages/SQS';
import LambdaPage from './pages/Lambda';
import ApiGatewayPage from './pages/ApiGateway';
import SecretsManagerPage from './pages/SecretsManager';
import EventBridgePage from './pages/EventBridge';
import CognitoPage from './pages/Cognito';
import SESPage from './pages/SES';
import SNSPage from './pages/SNS';
import VPCPage from './pages/VPC';
import RDSPage from './pages/RDS';
import IAMPage from './pages/IAM';
import KMSPage from './pages/KMS';
import Route53Page from './pages/Route53';
import ACMPage from './pages/ACM';
import CloudFrontPage from './pages/CloudFront';
import CloudFormationPage from './pages/CloudFormation';
import CloudWatchPage from './pages/CloudWatch';
import EC2Page from './pages/EC2';
import S3Page from './pages/S3';
import SSMPage from './pages/SSM';
import VerifyPage from './pages/Verify';
import InspectorPage from './pages/Inspector';
import BillingPage from './pages/Billing';

export default function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Dashboard />} />
        <Route path="inspector" element={<InspectorPage />} />
        <Route path="billing" element={<BillingPage />} />
        <Route path="dynamodb" element={<DynamoDBPage />} />
        <Route path="sqs" element={<SQSPage />} />
        <Route path="ssm" element={<SSMPage />} />
        <Route path="s3" element={<S3Page />} />
        <Route path="ec2" element={<EC2Page />} />
        <Route path="lambda" element={<LambdaPage />} />
        <Route path="apigateway" element={<ApiGatewayPage />} />
        <Route path="secretsmanager" element={<SecretsManagerPage />} />
        <Route path="eventbridge" element={<EventBridgePage />} />
        <Route path="cognito" element={<CognitoPage />} />
        <Route path="ses" element={<SESPage />} />
        <Route path="sns" element={<SNSPage />} />
        <Route path="vpc" element={<VPCPage />} />
        <Route path="rds" element={<RDSPage />} />
        <Route path="iam" element={<IAMPage />} />
        <Route path="kms" element={<KMSPage />} />
        <Route path="route53" element={<Route53Page />} />
        <Route path="acm" element={<ACMPage />} />
        <Route path="cloudfront" element={<CloudFrontPage />} />
        <Route path="cloudformation" element={<CloudFormationPage />} />
        <Route path="cloudwatch" element={<CloudWatchPage />} />
        <Route path="verify" element={<VerifyPage />} />
      </Route>
    </Routes>
  );
}
