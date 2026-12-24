import * as cdk from 'aws-cdk-lib';
import * as lightsail from 'aws-cdk-lib/aws-lightsail';
import { Construct } from 'constructs';

export class LightsailStack extends cdk.Stack {
  constructor(scope: Construct, id: string, props?: cdk.StackProps) {
    super(scope, id, props);

    const adminCidr = this.node.tryGetContext('adminCidr') ?? '0.0.0.0/0';
    const availabilityZone = this.node.tryGetContext('availabilityZone') ?? 'ap-northeast-1a';

    const instanceName = 'edgefleet-app';
    const instance = new lightsail.CfnInstance(this, 'AppInstance', {
      instanceName,
      availabilityZone,
      blueprintId: 'ubuntu_24_04',
      bundleId: 'small_3_0',
      networking: {
        ports: [
          {
            fromPort: 80,
            toPort: 80,
            protocol: 'tcp',
            cidrs: [adminCidr],
            accessFrom: 'Custom',
            accessType: 'Public',
          },
          {
            fromPort: 22,
            toPort: 22,
            protocol: 'tcp',
            cidrs: [adminCidr],
            accessFrom: 'Custom',
            accessType: 'Public',
          },
        ],
      },
    });

    const staticIp = new lightsail.CfnStaticIp(this, 'StaticIp', {
      staticIpName: 'edgefleet-app-static-ip',
      attachedTo: instanceName,
    });
    staticIp.node.addDependency(instance);

    new cdk.CfnOutput(this, 'InstanceName', { value: instanceName });
    new cdk.CfnOutput(this, 'StaticIpAddress', { value: staticIp.attrIpAddress });
    new cdk.CfnOutput(this, 'AdminCidr', { value: adminCidr });
  }
}
