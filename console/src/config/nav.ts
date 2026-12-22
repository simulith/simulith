import {
  Activity,
  Boxes,
  Braces,
  CreditCard,
  CloudCog,
  Cloudy,
  Cpu,
  Database,
  FileCheck2,
  Gauge,
  Globe2,
  HardDrive,
  KeyRound,
  KeySquare,
  LockKeyhole,
  Mail,
  Network,
  Radio,
  RadioTower,
  Route,
  Server,
  ShieldCheck,
  Terminal,
  Users,
  type LucideIcon,
} from "lucide-react";

export type NavItem = {
  key: string;
  label: string;
  to: string;
  icon: LucideIcon;
  unsupported?: boolean;
  unsupportedHint?: string;
};

export type NavGroup = {
  label: string;
  items: NavItem[];
};

export const navGroups: NavGroup[] = [
  {
    label: "Overview",
    items: [
      { key: "dashboard", label: "Dashboard", to: "/", icon: Gauge },
      { key: "inspector", label: "Request Inspector", to: "/inspector", icon: Terminal },
      { key: "verify", label: "Verify", to: "/verify", icon: FileCheck2 },
      { key: "billing", label: "Billing", to: "/billing", icon: CreditCard },
    ],
  },
  {
    label: "Data",
    items: [
      { key: "dynamodb", label: "DynamoDB", to: "/dynamodb", icon: Database },
      { key: "s3", label: "S3", to: "/s3", icon: HardDrive },
    ],
  },
  {
    label: "App integration",
    items: [
      { key: "sqs", label: "SQS", to: "/sqs", icon: Boxes },
      { key: "sns", label: "SNS", to: "/sns", icon: Radio },
      { key: "eventbridge", label: "EventBridge", to: "/eventbridge", icon: RadioTower },
      { key: "ses", label: "SES", to: "/ses", icon: Mail },
    ],
  },
  {
    label: "Compute",
    items: [
      { key: "ec2", label: "EC2", to: "/ec2", icon: Cpu },
      { key: "lambda", label: "Lambda", to: "/lambda", icon: Braces },
      { key: "apigateway", label: "API Gateway", to: "/apigateway", icon: Route },
    ],
  },
  {
    label: "Management",
    items: [
      { key: "ssm", label: "SSM", to: "/ssm", icon: KeySquare },
      { key: "cloudformation", label: "CloudFormation", to: "/cloudformation", icon: CloudCog },
      { key: "cloudwatch", label: "CloudWatch", to: "/cloudwatch", icon: Activity },
    ],
  },
  {
    label: "Security",
    items: [
      { key: "secretsmanager", label: "Secrets Manager", to: "/secretsmanager", icon: LockKeyhole },
      { key: "cognito", label: "Cognito", to: "/cognito", icon: Users },
      { key: "iam", label: "IAM", to: "/iam", icon: ShieldCheck },
      { key: "kms", label: "KMS", to: "/kms", icon: KeyRound },
    ],
  },
  {
    label: "Networking",
    items: [
      { key: "vpc", label: "VPC", to: "/vpc", icon: Network },
      { key: "rds", label: "RDS", to: "/rds", icon: Server },
      { key: "route53", label: "Route 53", to: "/route53", icon: Globe2 },
      { key: "acm", label: "ACM", to: "/acm", icon: FileCheck2 },
      { key: "cloudfront", label: "CloudFront", to: "/cloudfront", icon: Cloudy },
    ],
  },
];

export const allNav: NavItem[] = navGroups.flatMap((group) => group.items);

export function getNavItemByPath(pathname: string): NavItem | undefined {
  if (pathname === "/" || pathname === "") {
    return allNav.find((item) => item.to === "/");
  }
  return allNav.find((item) => item.to !== "/" && pathname.startsWith(item.to));
}
