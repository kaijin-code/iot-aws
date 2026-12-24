#!/usr/bin/env node
import * as cdk from 'aws-cdk-lib';
import { CoreStack } from '../lib/core-stack';
import { LightsailStack } from '../lib/lightsail-stack';

const app = new cdk.App();

const account = app.node.tryGetContext('account') ?? process.env.CDK_DEFAULT_ACCOUNT;
const region = app.node.tryGetContext('region') ?? process.env.CDK_DEFAULT_REGION ?? 'ap-northeast-1';
const env = { account, region };

new CoreStack(app, 'EdgeFleetCoreStack', {
  env,
  description: 'EdgeFleet IoT core resources: SQS ingest queue, IoT Rules, device template policy, IAM role, CloudWatch log group',
});

new LightsailStack(app, 'EdgeFleetLightsailStack', {
  env,
  description: 'EdgeFleet IoT application host (Lightsail). Deploy only when the app deployment milestone begins; destroy after acceptance.',
});
