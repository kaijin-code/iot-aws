import * as cdk from 'aws-cdk-lib';
import * as iam from 'aws-cdk-lib/aws-iam';
import * as iot from 'aws-cdk-lib/aws-iot';
import * as logs from 'aws-cdk-lib/aws-logs';
import * as sqs from 'aws-cdk-lib/aws-sqs';
import { Construct } from 'constructs';

const RULES: Array<{ id: string; name: string; sql: string }> = [
  {
    id: 'TelemetryRule',
    name: 'edgefleet_telemetry_to_sqs',
    sql: "SELECT *, topic(3) AS thingName, 'telemetry' AS messageType FROM 'edgefleet/v1/+/telemetry'",
  },
  {
    id: 'EventsRule',
    name: 'edgefleet_events_to_sqs',
    sql: "SELECT *, topic(3) AS thingName, 'event' AS messageType FROM 'edgefleet/v1/+/events'",
  },
  {
    id: 'ConfigAckRule',
    name: 'edgefleet_config_ack_to_sqs',
    sql: "SELECT *, topic(3) AS thingName, 'config-ack' AS messageType FROM 'edgefleet/v1/+/config/ack'",
  },
  {
    id: 'LifecycleConnectedRule',
    name: 'edgefleet_lifecycle_connected_to_sqs',
    sql: "SELECT *, topic(5) AS thingName, 'lifecycle' AS messageType FROM '$aws/events/presence/connected/+'",
  },
  {
    id: 'LifecycleDisconnectedRule',
    name: 'edgefleet_lifecycle_disconnected_to_sqs',
    sql: "SELECT *, topic(5) AS thingName, 'lifecycle' AS messageType FROM '$aws/events/presence/disconnected/+'",
  },
];

export class CoreStack extends cdk.Stack {
  constructor(scope: Construct, id: string, props?: cdk.StackProps) {
    super(scope, id, props);

    const account = cdk.Stack.of(this).account;
    const region = cdk.Stack.of(this).region;

    const dlq = new sqs.Queue(this, 'IngestDLQ', {
      queueName: 'edgefleet-ingest-dlq',
      retentionPeriod: cdk.Duration.days(14),
    });

    const ingestQueue = new sqs.Queue(this, 'IngestQueue', {
      queueName: 'edgefleet-ingest',
      visibilityTimeout: cdk.Duration.seconds(30),
      deadLetterQueue: { queue: dlq, maxReceiveCount: 5 },
    });

    const ruleRole = new iam.Role(this, 'IotRuleRole', {
      roleName: 'edgefleet-iot-rule-role',
      assumedBy: new iam.ServicePrincipal('iot.amazonaws.com'),
      description: 'Allows AWS IoT Rules to send messages to the edgefleet-ingest SQS queue',
    });
    ingestQueue.grantSendMessages(ruleRole);

    for (const rule of RULES) {
      const cfnRule = new iot.CfnTopicRule(this, rule.id, {
        ruleName: rule.name,
        topicRulePayload: {
          sql: rule.sql,
          awsIotSqlVersion: '2016-03-23',
          ruleDisabled: false,
          description: `EdgeFleet ingest rule (${rule.name})`,
          actions: [
            {
              sqs: {
                queueUrl: ingestQueue.queueUrl,
                roleArn: ruleRole.roleArn,
                useBase64: false,
              },
            },
          ],
        },
      });
      cfnRule.node.addDependency(ruleRole, ingestQueue, dlq);
    }

    // Must stay aligned with backend/internal/provisioning/policy.go (IoT policy limit: 2048 chars).
    const thingVar = '${iot:Connection.Thing.ThingName}';
    const clientIdVar = '${iot:ClientId}';
    const base = `arn:aws:iot:${region}:${account}`;
    const shadowBase = `${base}:topic/$aws/things/${clientIdVar}/shadow/name/config`;
    const shadowFilterBase = `${base}:topicfilter/$aws/things/${clientIdVar}/shadow/name/config`;

    new iot.CfnPolicy(this, 'DeviceTemplatePolicy', {
      policyName: 'edgefleet-device-template',
      policyDocument: {
        Version: '2012-10-17',
        Statement: [
          {
            Effect: 'Allow',
            Action: ['iot:Connect'],
            Resource: [`${base}:client/${thingVar}`],
          },
          {
            Effect: 'Allow',
            Action: ['iot:Publish'],
            Resource: [
              `${base}:topic/edgefleet/v1/${clientIdVar}/telemetry`,
              `${base}:topic/edgefleet/v1/${clientIdVar}/events`,
              `${base}:topic/edgefleet/v1/${clientIdVar}/config/ack`,
            ],
          },
          {
            Effect: 'Allow',
            Action: ['iot:Publish'],
            Resource: [`${shadowBase}/get`, `${shadowBase}/update`],
          },
          {
            Effect: 'Allow',
            Action: ['iot:Subscribe'],
            Resource: [
              `${shadowFilterBase}/get/accepted`,
              `${shadowFilterBase}/get/rejected`,
              `${shadowFilterBase}/update/accepted`,
              `${shadowFilterBase}/update/rejected`,
              `${shadowFilterBase}/update/delta`,
            ],
          },
          {
            Effect: 'Allow',
            Action: ['iot:Receive'],
            Resource: [
              `${shadowBase}/get/accepted`,
              `${shadowBase}/get/rejected`,
              `${shadowBase}/update/accepted`,
              `${shadowBase}/update/rejected`,
              `${shadowBase}/update/delta`,
            ],
          },
        ],
      },
    });

    new logs.LogGroup(this, 'AppLogGroup', {
      logGroupName: '/edgefleet/v1/app',
      retention: logs.RetentionDays.ONE_WEEK,
      removalPolicy: cdk.RemovalPolicy.DESTROY,
    });

    new cdk.CfnOutput(this, 'IngestQueueUrl', { value: ingestQueue.queueUrl });
    new cdk.CfnOutput(this, 'IngestQueueArn', { value: ingestQueue.queueArn });
    new cdk.CfnOutput(this, 'IngestDlqArn', { value: dlq.queueArn });
    new cdk.CfnOutput(this, 'IotRuleRoleArn', { value: ruleRole.roleArn });
  }
}
