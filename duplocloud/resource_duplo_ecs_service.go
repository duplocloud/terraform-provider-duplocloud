package duplocloud

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/duplocloud/terraform-provider-duplocloud/duplosdk"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// DuploEcsServiceSchema returns a Terraform resource schema for an ECS Service
func ecsServiceSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"tenant_id": {
			Description:  "The GUID of the tenant that the service will be created in.",
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true, //switch tenant
			ValidateFunc: validation.IsUUID,
		},
		"name": {
			Description: "The name of the service to create.",
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
		},
		"task_definition": {
			Description: "The ARN of the task definition to use.",
			Type:        schema.TypeString,
			Required:    true,
		},
		"replicas": {
			Description: "The number of container replicas to create.",
			Type:        schema.TypeInt,
			Required:    true,
		},
		"health_check_grace_period_seconds": {
			Type:     schema.TypeInt,
			Optional: true,
			Default:  0,
		},
		"old_task_definition_buffer_size": {
			Description: "The number of older task definitions to retain in AWS.",
			Type:        schema.TypeInt,
			Optional:    true,
			Default:     10,
		},
		"is_target_group_only": {
			Type:     schema.TypeBool,
			ForceNew: true,
			Optional: true,
			Default:  false,
		},
		"target_group_arns": {
			Type:     schema.TypeSet,
			Computed: true,
			Elem:     &schema.Schema{Type: schema.TypeString},
		},
		"index": {
			Description: "The index of the ecs service.",
			Type:        schema.TypeInt,
			Computed:    true,
		},
		"dns_prfx": {
			Description: "The DNS prefix to assign to this service's load balancer.",
			Type:        schema.TypeString,
			Optional:    true,
		},
		"wait_until_targets_ready": {
			Description:      "Whether or not to wait until all target groups are created for ecs service, after creation.",
			Type:             schema.TypeBool,
			Optional:         true,
			Default:          true,
			DiffSuppressFunc: diffSuppressWhenNotCreating,
		},
		"load_balancer": {
			Description: "Zero or more load balancer configurations to associate with this service.",
			Type:        schema.TypeList,
			Optional:    true,
			//ForceNew:    true,
			// MaxItems:    1,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"replication_controller_name": {
						Type:     schema.TypeString,
						Computed: true,
					},
					"lb_type": {
						Description: "The numerical index of the type of load balancer configuration to create.\n" +
							"Should be one of:\n\n" +
							"   - `0` : ELB (Classic Load Balancer)\n" +
							"   - `1` : ALB (Application Load Balancer)\n" +
							"   - `2` : Health-check Only (No Load Balancer)\n" +
							"   - `6` : NLB (Network Load Balancer)\n",
						Type:     schema.TypeInt,
						Optional: false,
						Required: true,
					},
					"port": {
						Description: "The backend port associated with this load balancer configuration.",
						Type:        schema.TypeString,
						Optional:    false,
						Required:    true,
					},
					"protocol": {
						Description: "The frontend protocol associated with this load balancer configuration.",
						Type:        schema.TypeString,
						Optional:    false,
						Required:    true,
					},
					"external_port": {
						Description: "The frontend port associated with this load balancer configuration.",
						Type:        schema.TypeInt,
						Optional:    false,
						Required:    true,
					},
					"target_group_count": {
						Description: "Number of Load Balancer target group to associate with the service.",
						Type:        schema.TypeInt,
						Optional:    false,
						Required:    true,
					},
					"backend_protocol": {
						Description: "The backend protocol associated with this load balancer configuration.",
						Type:        schema.TypeString,
						Optional:    true,
						Computed:    true,
						Deprecated:  "Use 'backend_protocol_version' instead.",
					},
					"backend_protocol_version": {
						Description: "The backend protocol version associated with this load balancer configuration.",
						Type:        schema.TypeString,
						Optional:    true,
						Computed:    true,
						ValidateFunc: validation.StringInSlice([]string{
							"HTTP1",
							"HTTP2",
							"GRPC",
						}, false),
					},
					"is_internal": {
						Description: "Whether or not to create an internal load balancer.",
						Type:        schema.TypeBool,
						Optional:    true,
						Required:    false,
						Default:     false,
					},
					"health_check_url": {
						Description: "The health check URL to associate with this load balancer configuration. Not applicable for NLB",
						Type:        schema.TypeString,
						Optional:    true,
						Required:    false,
					},
					"certificate_arn": {
						Description: "The ARN of an ACM certificate to associate with this load balancer.  Only applicable for HTTPS.",
						Type:        schema.TypeString,
						Optional:    true,
						Required:    false,
					},
					"load_balancer_name": {
						Description: "The load balancer name.",
						Type:        schema.TypeString,
						Computed:    true,
					},
					"load_balancer_arn": {
						Description: "The load balancer ARN.",
						Type:        schema.TypeString,
						Computed:    true,
					},
					"index": {
						Description: "The load balancer Index.",
						Type:        schema.TypeInt,
						Computed:    true,
					},
					"enable_access_logs": {
						Description: "Whether or not to enable access logs.  When enabled, Duplo will send access logs to a centralized S3 bucket per plan",
						Type:        schema.TypeBool,
						Optional:    true,
						Computed:    true,
					},
					"http_to_https_redirect": {
						Description: "Whether or not the load balancer should redirect HTTP to HTTPS.",
						Type:        schema.TypeBool,
						Optional:    true,
						Computed:    true,
					},
					"drop_invalid_headers": {
						Description: "Whether or not to drop invalid HTTP headers received by the load balancer.",
						Type:        schema.TypeBool,
						Optional:    true,
						Computed:    true,
					},
					"idle_timeout": {
						Description: "The time in seconds that the connection is allowed to be idle. Only valid for Load Balancers of type `application`.",
						Type:        schema.TypeInt,
						Optional:    true,
						Computed:    true,
					},
					"tcp_idle_timeout_seconds": {
						Description:  "The time in seconds that a TCP connection is allowed to be idle. Only applicable for TCP/TLS listeners on Load Balancers of type `network` (`lb_type = 6`). Valid values are between `60` and `6000`. AWS defaults to `350` when unset; the applied value is reflected in state once the backend reports it.",
						Type:         schema.TypeInt,
						Optional:     true,
						Computed:     true,
						ValidateFunc: validation.IntBetween(60, 6000),
					},
					"ssl_policy": awsLbSslPolicySchema(),
					"webaclid": {
						Description: "The ARN of a web application firewall to associate this load balancer.",
						Type:        schema.TypeString,
						Optional:    true,
						Computed:    true,
					},
					"health_check_config": {
						Description: "Health check configuration for this load balancer. Not applicable for NLB",
						Type:        schema.TypeList,
						Optional:    true,
						MaxItems:    1,
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"healthy_threshold_count": {
									Type:     schema.TypeInt,
									Optional: true,
									Computed: true,
								},
								"unhealthy_threshold_count": {
									Type:     schema.TypeInt,
									Optional: true,
									Computed: true,
								},
								"health_check_timeout_seconds": {
									Type:     schema.TypeInt,
									Optional: true,
									Computed: true,
								},
								"health_check_interval_seconds": {
									Type:     schema.TypeInt,
									Optional: true,
									Computed: true,
								},
								"http_success_code": {
									Type:     schema.TypeString,
									Optional: true,
									Computed: true,
								},
								"grpc_success_code": {
									Type:     schema.TypeString,
									Optional: true,
									Computed: true,
								},
								"health_check_port": {
									Type:        schema.TypeInt,
									Optional:    true,
									Computed:    true,
									Description: "The port the load balancer uses when performing health checks on targets. If not specified, it will be treated as the traffic port.",
								},
							},
						},
					},
				},
			},
		},
		"capacity_provider_strategy": {
			Type:     schema.TypeList,
			Optional: true,
			Computed: true,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"base": {
						Description: "The number of tasks, at a minimum, to run on the specified capacity provider.",
						Type:        schema.TypeInt,
						Optional:    true,
						Computed:    true,
					},
					"weight": {
						Description: "The relative percentage of the total number of launched tasks that should use the specified capacity provider.",
						Type:        schema.TypeInt,
						Optional:    true,
						Computed:    true,
					},
					"capacity_provider": {
						Description: "Name of the capacity provider." +
							" Should be one of:\n" +
							" 	- FARGATE\n" +
							" 	- FARGATE_SPOT\n" +
							" 	- ASG fullname: Used when asg created with agent platform ECS",
						Type:     schema.TypeString,
						Required: true,
					},
				},
			},
		},
		"placement_strategy": {
			Type:        schema.TypeList,
			MaxItems:    5,
			Optional:    true,
			Description: "Service level strategy rules that are taken into consideration during task placement. List from top to bottom in order of precedence. The maximum number of `placement_strategy` blocks is `5`",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"type": {
						Description:  "Type of placement strategy. Must be one of: `binpack`, `random`, or `spread`",
						Type:         schema.TypeString,
						Required:     true,
						ValidateFunc: validation.StringInSlice([]string{"binpack", "random", "spread"}, false),
					},
					"field": {
						Description: "For the spread placement strategy, valid values are instanceId, or any platform or custom attribute that is applied to a container instance. For the binpack type, valid values are memory and cpu. For the random type, this attribute is not needed. For more information, see [PlacementStrategy](https://docs.aws.amazon.com/AmazonECS/latest/APIReference/API_PlacementStrategy.html)",
						Type:        schema.TypeString,
						Optional:    true,
					},
				},
			},
		},
		"placement_constraint": {
			Type:        schema.TypeList,
			MaxItems:    10,
			Optional:    true,
			Description: "Rules that are taken into consideration during task placement. Maximum number of `placement_constraints` is `10`",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"type": {
						Description:  "Type of constraint. The only valid values at this time are `memberOf` and `distinctInstance`",
						Type:         schema.TypeString,
						Required:     true,
						ValidateFunc: validation.StringInSlice([]string{"memberOf", "distinctInstance"}, false),
					},
					"expression": {
						Description: "Cluster Query Language expression to apply to the constraint. Does not need to be specified for the distinctInstance type. For more information, see [Cluster Query Language in the Amazon EC2 Container Service Developer Guide](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/cluster-query-language.html).",
						Type:        schema.TypeString,
						Optional:    true,
					},
				},
			},
		},
		"deployment_configuration": {
			Type:     schema.TypeList,
			MaxItems: 1,
			Optional: true,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"minimum_healthy_percent": {
						Type:        schema.TypeInt,
						Optional:    true,
						Computed:    true,
						Description: "Specifies the minimum percentage of tasks that must remain in the RUNNING state during a deployment",
					},
					"maximum_percent": {
						Type:         schema.TypeInt,
						Optional:     true,
						Computed:     true,
						Description:  "Specifies the maximum percentage of tasks that can run at once during a deployment.",
						ValidateFunc: validation.IntAtLeast(100),
					},
					"enable_circuit_breaker": {
						Type:        schema.TypeBool,
						Optional:    true,
						Default:     false,
						Description: "Enables ECS deployment circuit breaker to stop deployments on failures.",
					},
					"rollback_circuit_breaker": {
						Type:        schema.TypeBool,
						Optional:    true,
						Default:     false,
						Description: "Enables automatic rollback when the circuit breaker detects a failed deployment.",
					},
					"alarms": {
						Type:     schema.TypeList,
						Optional: true,
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"enable": {
									Type:        schema.TypeBool,
									Optional:    true,
									Default:     false,
									Description: "Enables or disables CloudWatch alarm monitoring during deployments.",
								},
								"rollback": {
									Type:        schema.TypeBool,
									Optional:    true,
									Default:     false,
									Description: "Automatically rolls back the deployment if any configured CloudWatch alarm enters ALARM state.",
								},
								"names": {
									Type:        schema.TypeList,
									Description: "Names of CloudWatch alarms that ECS monitors during deployments.",
									Optional:    true,
									Elem: &schema.Schema{
										Type: schema.TypeString,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// SCHEMA for resource crud
func resourceDuploEcsService() *schema.Resource {
	return &schema.Resource{
		Description: "`duplocloud_ecs_service` manages a Amazon ECS service in Duplo.",

		ReadContext:   resourceDuploEcsServiceRead,
		CreateContext: resourceDuploEcsServiceCreate,
		UpdateContext: resourceDuploEcsServiceUpdate,
		DeleteContext: resourceDuploEcsServiceDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(15 * time.Minute),
			Update: schema.DefaultTimeout(15 * time.Minute),
			Delete: schema.DefaultTimeout(15 * time.Minute),
		},
		Schema:        ecsServiceSchema(),
		CustomizeDiff: validateEcsServiceParameters,
	}
}

func validateEcsServiceParameters(ctx context.Context, diff *schema.ResourceDiff, m interface{}) error {
	return validateRawLbConfigSslPolicies(diff.GetRawConfig(), "load_balancer", plannedLbStringFromDiff(diff))
}

// READ resource
func resourceDuploEcsServiceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[TRACE] resourceDuploEcsServiceRead ******** start")

	// Get the object from Duplo, detecting a missing object
	c := m.(*duplosdk.Client)
	duplo, clientError := c.EcsServiceGetV2(d.Id())
	if duplo == nil {
		d.SetId("")
		return nil
	}
	if clientError != nil {
		// TODO - Remove ServiceNotFoundException check once backend returns error code 404, Currenlty its 400.
		if clientError.Status() == 404 || strings.Contains(clientError.Error(), "ServiceNotFoundException") {
			log.Printf("[DEBUG] resourceDuploEcsServiceRead: ECS Service %s not found for tenantId %s, removing from state", d.Id(), d.Get("tenant_id"))
			d.SetId("")
			return nil
		}
		return diag.FromErr(clientError)
	}

	diags := flattenDuploEcsService(d, duplo, c)
	log.Printf("[TRACE] resourceDuploEcsServiceRead ******** end")
	return diags
}

// CREATE resource
func resourceDuploEcsServiceCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return resourceDuploEcsServiceCreateOrUpdate(ctx, d, m, false)
}

// UPDATE resource
func resourceDuploEcsServiceUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return resourceDuploEcsServiceCreateOrUpdate(ctx, d, m, true)
}

func resourceDuploEcsServiceCreateOrUpdate(ctx context.Context, d *schema.ResourceData, m interface{}, updating bool) diag.Diagnostics {
	var err error

	tenantID := d.Get("tenant_id").(string)

	// Create the request object.
	duplo := ecsServiceFromState(d)

	log.Printf("[TRACE] resourceDuploEcsServiceCreateOrUpdate(%s, %s): start", tenantID, duplo.Name)

	// Create the ECS service.
	c := m.(*duplosdk.Client)
	rpObject, err := c.EcsServiceCreateOrUpdate(tenantID, duplo, updating)
	if err != nil {
		return diag.FromErr(err)
	}
	id := fmt.Sprintf("v2/subscriptions/%s/EcsServiceApiV2/%s", tenantID, duplo.Name)
	if !updating {
		d.SetId(id)
	}

	// The rest of this logic only applies if we have load balancer configurations.
	if len(*duplo.LBConfigurations) > 0 {

		// Next, we need to apply load balancer settings.
		err = updateEcsServiceAwsLbSettings(tenantID, duplo.Name, d, c)
		if err != nil {
			return diag.Errorf("Error applying ECS load balancer settings '%s': %s", d.Id(), err)
		}

		// Workaround for broken v3 backend - reread the LB configs from duplo
		if rpObject.Name == "" {
			rpObject, err = c.EcsServiceGetV2(id)
			if rpObject == nil {
				return diag.Errorf("Error reading ECS load balancers '%s': %s", d.Id(), err)
			}
			if err != nil {
				return diag.FromErr(err)
			}
		}

		if d.Get("wait_until_targets_ready") == nil || d.Get("wait_until_targets_ready").(bool) {
			tgErr := ecsServiceWaitUntilTargetGroupsReady(d, ctx, c, tenantID, rpObject, d.Timeout("create"))
			if tgErr != nil {
				return diag.FromErr(tgErr)
			}
		}
	}

	diags := resourceDuploEcsServiceRead(ctx, d, m)
	log.Printf("[TRACE] resourceDuploEcsServiceCreate ******** end")
	return diags
}

// DELETE resource
func resourceDuploEcsServiceDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[TRACE] resourceDuploEcsServiceDelete ******** start")

	// Check if the object exists before attempting a delete.
	c := m.(*duplosdk.Client)
	duplo, err := c.EcsServiceGetV2(d.Id())
	if err != nil || duplo != nil {
		err = c.EcsServiceDelete(d.Id())
		if err != nil {
			// TODO - Remove ServiceNotFoundException check once backend returns error code 404, Currenlty its 400.
			if err.Status() == 404 || strings.Contains(err.Error(), "ServiceNotFoundException") {
				log.Printf("[DEBUG] resourceDuploEcsServiceDelete: ECS Service %s not found for tenantId %s, removing from state", d.Id(), d.Get("tenant_id"))
				return nil
			}
			return diag.FromErr(err)
		}
	}

	// Wait for 40 seconds to avoid race condition.
	time.Sleep(time.Duration(40) * time.Second)

	log.Printf("[TRACE] resourceDuploEcsServiceDelete ******** end")
	return nil
}

func flattenDuploEcsService(d *schema.ResourceData, duplo *duplosdk.DuploEcsService, c *duplosdk.Client) diag.Diagnostics {

	// First, convert things into simple scalars
	d.Set("tenant_id", duplo.TenantID)
	d.Set("name", duplo.Name)
	d.Set("task_definition", duplo.TaskDefinition)
	d.Set("replicas", duplo.Replicas)
	d.Set("health_check_grace_period_seconds", duplo.HealthCheckGracePeriodSeconds)
	d.Set("old_task_definition_buffer_size", duplo.OldTaskDefinitionBufferSize)
	d.Set("is_target_group_only", duplo.IsTargetGroupOnly)
	d.Set("dns_prfx", duplo.DNSPrfx)
	d.Set("index", duplo.Index)

	loadBalancers, err := flattenDuploEcsServiceLbs(duplo, c)
	if err != nil {
		return diag.FromErr(err)
	}
	d.Set("load_balancer", loadBalancers)
	if duplo.CapacityProviderStrategy != nil && len(*duplo.CapacityProviderStrategy) > 0 {
		d.Set("capacity_provider_strategy", flattenCapacityProviderStrategies(duplo.CapacityProviderStrategy))
	}
	if duplo.PlacementStrategy != nil && len(*duplo.PlacementStrategy) > 0 {
		d.Set("placement_strategy", flattenPlacementStrategies(duplo.PlacementStrategy))
	}

	if duplo.PlacementConstraints != nil && len(*duplo.PlacementConstraints) > 0 {
		d.Set("placement_constraint", flattenPlacementConstraints(duplo.PlacementConstraints))
	}
	if duplo.DeploymentConfiguration != nil {
		d.Set("deployment_configuration", flattenDeploumentConfiguration(duplo.DeploymentConfiguration))
	}

	// Populate target_group_arns, always setting it to avoid stale state.
	// Only persist ARNs when required target groups are confirmed created (rp == true).
	targetGroupArns := []string{}
	if duplo.LBConfigurations != nil && len(*duplo.LBConfigurations) > 0 {
		rp, err, arns := c.EcsServiceRequiredTargetGroupsCreated(duplo.TenantID, duplo)
		if err != nil {
			return diag.FromErr(err)
		}
		if rp && len(arns) > 0 {
			targetGroupArns = arns
		}
	}
	d.Set("target_group_arns", targetGroupArns)

	return nil
}

func flattenDeploumentConfiguration(duplo *duplosdk.DuploEcsDeploymentConfiguration) []interface{} {
	m := map[string]interface{}{}
	m["maximum_percent"] = duplo.MaximumPercent
	m["minimum_healthy_percent"] = duplo.MinimumHealthyPercent
	if duplo.DeploymentCircuitBreaker != nil {
		m["enable_circuit_breaker"] = duplo.DeploymentCircuitBreaker.Enable
		m["rollback_circuit_breaker"] = duplo.DeploymentCircuitBreaker.Rollback
	}
	if duplo.Alarms != nil {
		m["alarms"] = flattenAlarms(duplo.Alarms)
	}
	return []interface{}{m}
}
func flattenAlarms(duplo *duplosdk.DuploEcsDeploymentConfigAlarms) []interface{} {
	m := map[string]interface{}{}
	m["names"] = duplo.AlarmNames
	m["rollback"] = duplo.Rollback
	m["enable"] = duplo.Enable
	return []interface{}{m}
}
func flattenDuploEcsServiceLbs(duplo *duplosdk.DuploEcsService, c *duplosdk.Client) ([]map[string]interface{}, error) {
	// Next, convert things into structured data.
	loadBalancers := ecsLoadBalancersToState(duplo.Name, duplo.LBConfigurations)

	// Retrieve the load balancer settings.
	if len(loadBalancers) > 0 {
		for _, lbc := range loadBalancers {
			err := readEcsServiceAwsLbSettings(duplo.TenantID, duplo.Name, lbc, c)
			if err != nil {
				return nil, err
			}
		}
	}

	return loadBalancers, nil
}

// EcsServiceFromState converts resource data respresenting an ECS Service to a Duplo SDK object.
func ecsServiceFromState(d *schema.ResourceData) *duplosdk.DuploEcsService {
	duploObject := duplosdk.DuploEcsService{}

	// First, convert things into simple scalars
	duploObject.Name = d.Get("name").(string)
	duploObject.TaskDefinition = d.Get("task_definition").(string)
	duploObject.Replicas = d.Get("replicas").(int)
	duploObject.HealthCheckGracePeriodSeconds = d.Get("health_check_grace_period_seconds").(int)
	duploObject.OldTaskDefinitionBufferSize = d.Get("old_task_definition_buffer_size").(int)
	duploObject.IsTargetGroupOnly = d.Get("is_target_group_only").(bool)
	duploObject.DNSPrfx = d.Get("dns_prfx").(string)

	// Next, convert things into structured data.
	duploObject.LBConfigurations = ecsLoadBalancersFromState(d)
	duploObject.CapacityProviderStrategy = expandCapacityProviderStrategies(d.Get("capacity_provider_strategy").([]interface{}))
	duploObject.PlacementStrategy = expandPlacementStrategies(d.Get("placement_strategy").([]interface{}))
	duploObject.PlacementConstraints = expandPlacementConstraint(d.Get("placement_constraint").([]interface{}))
	if val, ok := d.GetOk("deployment_configuration"); ok && val != nil {
		duploObject.DeploymentConfiguration = expandDeploymentConfiguration(val.([]interface{}))

	}
	return &duploObject
}
func expandDeploymentConfiguration(dc []interface{}) *duplosdk.DuploEcsDeploymentConfiguration {
	body := &duplosdk.DuploEcsDeploymentConfiguration{}
	m := dc[0].(map[string]interface{})
	body.MaximumPercent = m["maximum_percent"].(int)
	body.MinimumHealthyPercent = m["minimum_healthy_percent"].(int)
	body.DeploymentCircuitBreaker = &duplosdk.DuploEcsDeploymentCircuitBreaker{
		Enable:   m["enable_circuit_breaker"].(bool),
		Rollback: m["rollback_circuit_breaker"].(bool),
	}
	if v, ok := m["alarms"]; ok && v != nil {
		alarms := v.([]interface{})
		alarmBody := &duplosdk.DuploEcsDeploymentConfigAlarms{}
		for _, alarm := range alarms {
			ma := alarm.(map[string]interface{})
			alarmBody.Enable = ma["enable"].(bool)
			alarmBody.Rollback = ma["rollback"].(bool)
			if v, ok := ma["names"].([]interface{}); ok && len(v) > 0 {
				s := []string{}
				for _, name := range v {
					s = append(s, name.(string))

				}
				alarmBody.AlarmNames = s

			}
		}
		body.Alarms = alarmBody
	}

	return body
}
func ecsLoadBalancersToState(name string, lbcs *[]duplosdk.DuploEcsServiceLbConfig) []map[string]interface{} {
	log.Printf("[TRACE] ecsLoadBalancersToState ******** start")
	if lbcs == nil {
		return nil
	}

	var ary []map[string]interface{}

	for _, lbc := range *lbcs {
		jo := make(map[string]interface{})
		jo["replication_controller_name"] = name
		jo["lb_type"] = lbc.LbType
		jo["port"] = lbc.Port
		jo["protocol"] = lbc.Protocol
		jo["target_group_count"] = lbc.TgCount
		jo["backend_protocol"] = lbc.BackendProtocol
		jo["backend_protocol_version"] = lbc.BackendProtocol
		jo["external_port"] = lbc.ExternalPort
		jo["is_internal"] = lbc.IsInternal
		jo["health_check_url"] = lbc.HealthCheckURL
		jo["certificate_arn"] = lbc.CertificateArn
		jo["index"] = lbc.LbIndex
		jo["tcp_idle_timeout_seconds"] = lbc.TcpIdleTimeoutSeconds
		jo["ssl_policy"] = lbc.SslPolicy
		hcConfig := ecsLoadBalancersHealthCheckConfigToState(lbc.HealthCheckConfig)
		if hcConfig != nil {
			jo["health_check_config"] = []interface{}{hcConfig}
		}

		// Workaround for missing default value
		if lbc.BackendProtocol == "" && (lbc.Protocol == "HTTP" || lbc.Protocol == "HTTPS") {
			jo["backend_protocol"] = "HTTP1"
			jo["backend_protocol_version"] = "HTTP1"
		}

		ary = append(ary, jo)
	}
	log.Printf("[TRACE] ecsLoadBalancersToState ******** end")
	return ary
}

func ecsLoadBalancersHealthCheckConfigToState(hcc *duplosdk.DuploEcsServiceLbHealthCheckConfig) map[string]interface{} {
	log.Printf("[TRACE] ecsLoadBalancersHealthCheckConfigToState ******** start")
	if hcc == nil {
		return nil
	}
	configPresent := false
	config := make(map[string]interface{})
	if hcc.HealthyThresholdCount != 0 {
		config["healthy_threshold_count"] = hcc.HealthyThresholdCount
		configPresent = true
	}
	if hcc.UnhealthyThresholdCount != 0 {
		config["unhealthy_threshold_count"] = hcc.UnhealthyThresholdCount
		configPresent = true
	}

	if hcc.HealthCheckTimeoutSeconds != 0 {
		config["health_check_timeout_seconds"] = hcc.HealthCheckTimeoutSeconds
		configPresent = true
	}
	if hcc.HealthCheckIntervalSeconds != 0 {
		config["health_check_interval_seconds"] = hcc.HealthCheckIntervalSeconds
		configPresent = true
	}
	if len(hcc.HttpSuccessCode) > 0 {
		config["http_success_code"] = hcc.HttpSuccessCode
		configPresent = true
	}
	if len(hcc.GrpcSuccessCode) > 0 {
		config["grpc_success_code"] = hcc.GrpcSuccessCode
		configPresent = true
	}
	if hcc.HealthCheckPort != nil {
		config["health_check_port"] = *hcc.HealthCheckPort
		configPresent = true
	}
	if !configPresent {
		return nil
	}
	log.Printf("[TRACE] ecsLoadBalancersHealthCheckConfigToState ******** end")

	return config
}
func ecsLoadBalancersFromState(d *schema.ResourceData) *[]duplosdk.DuploEcsServiceLbConfig {
	lbList := d.Get("load_balancer").([]interface{})
	ary := make([]duplosdk.DuploEcsServiceLbConfig, 0, len(lbList))
	for _, v := range lbList {
		ary = append(ary, ecsLoadBalancerFromState(d, v.(map[string]interface{})))
	}

	log.Printf("[TRACE] ecsLoadBalancersFromState ********: have data")
	return &ary
}

func ecsLoadBalancerFromState(d *schema.ResourceData, lb map[string]interface{}) duplosdk.DuploEcsServiceLbConfig {
	log.Printf("[TRACE] ecsLoadBalancerFromState ********: have data")
	name := lb["replication_controller_name"].(string)
	backendProtocolVersion := ""
	if name == "" {
		name = d.Get("name").(string)
	}
	if v, ok := lb["backend_protocol"]; ok && v != "" {
		backendProtocolVersion = v.(string)
	} else if v, ok := lb["backend_protocol_version"]; ok && v != "" {
		backendProtocolVersion = v.(string)
	}
	lbConfig := duplosdk.DuploEcsServiceLbConfig{
		ReplicationControllerName: name,
		LbType:                    lb["lb_type"].(int),
		Port:                      lb["port"].(string),
		Protocol:                  lb["protocol"].(string),
		BackendProtocol:           backendProtocolVersion,
		ExternalPort:              lb["external_port"].(int),
		IsInternal:                lb["is_internal"].(bool),
		HealthCheckURL:            lb["health_check_url"].(string),
		CertificateArn:            lb["certificate_arn"].(string),
		TgCount:                   lb["target_group_count"].(int),
		IdleTimeout:               lb["idle_timeout"].(int),
		TcpIdleTimeoutSeconds:     lb["tcp_idle_timeout_seconds"].(int),
		SslPolicy: awsLbConfigSslPolicyToSend(lb["lb_type"].(int), lb["protocol"].(string),
			lb["certificate_arn"].(string), lb["ssl_policy"].(string)),
	}

	if lb["health_check_config"] != nil {
		hcc := lb["health_check_config"].([]interface{})
		if len(hcc) > 0 && hcc[0].(map[string]interface{}) != nil {
			lbConfig.HealthCheckConfig = ecsLoadBalancerHealthCheckConfigFromState(d, hcc[0].(map[string]interface{}))
		}
	}
	return lbConfig
}

func ecsLoadBalancerHealthCheckConfigFromState(d *schema.ResourceData, lbHealthConfig map[string]interface{}) *duplosdk.DuploEcsServiceLbHealthCheckConfig {
	log.Printf("[TRACE] ecsLoadBalancerHealthCheckConfigFromState ********: have data")
	hcc := duplosdk.DuploEcsServiceLbHealthCheckConfig{
		HealthyThresholdCount:      lbHealthConfig["healthy_threshold_count"].(int),
		UnhealthyThresholdCount:    lbHealthConfig["unhealthy_threshold_count"].(int),
		HealthCheckTimeoutSeconds:  lbHealthConfig["health_check_timeout_seconds"].(int),
		HealthCheckIntervalSeconds: lbHealthConfig["health_check_interval_seconds"].(int),
		HttpSuccessCode:            lbHealthConfig["http_success_code"].(string),
		GrpcSuccessCode:            lbHealthConfig["grpc_success_code"].(string),
	}

	// Only set HealthCheckPort if non-zero (0 means use traffic port, send nil to backend)
	if port := lbHealthConfig["health_check_port"].(int); port != 0 {
		hcc.HealthCheckPort = &port
	}

	return &hcc
}

func readEcsServiceAwsLbSettings(tenantID string, name string, lb map[string]interface{}, c *duplosdk.Client) error {
	// Next, look for load balancer settings.
	details, err := c.TenantGetLbDetailsInService(tenantID, name)
	if err != nil {
		return err
	}
	if details != nil && details.LoadBalancerArn != "" {

		// Populate load balancer details.
		lb["load_balancer_arn"] = details.LoadBalancerArn
		lb["load_balancer_name"] = details.LoadBalancerName
		loadBalancerID := base64.URLEncoding.EncodeToString([]byte(details.LoadBalancerArn))

		settings, err := c.TenantGetLbSettings(tenantID, loadBalancerID)
		if err != nil {
			return err
		}
		if settings != nil {

			// Populate load balancer settings.
			if settings.SecurityPolicyId == nil {
				lb["webaclid"] = ""
			} else {
				lb["webaclid"] = *settings.SecurityPolicyId
			}
			if settings.EnableAccessLogs == nil {
				lb["enable_access_logs"] = false
			} else {
				lb["enable_access_logs"] = *settings.EnableAccessLogs
			}
			if settings.EnableHttpToHttpsRedirect == nil {
				lb["http_to_https_redirect"] = false
			} else {
				lb["http_to_https_redirect"] = *settings.EnableHttpToHttpsRedirect
			}
			lb["idle_timeout"] = settings.Timeout
			if settings.Aws == nil {
				lb["drop_invalid_headers"] = false
			} else {
				lb["drop_invalid_headers"] = settings.Aws.DropInvalidHeaders
			}
		}
	}

	return nil
}

func updateEcsServiceAwsLbSettings(tenantID string, name string, d *schema.ResourceData, c *duplosdk.Client) error {
	var err error
	log.Printf("[TRACE] updateEcsServiceAwsLbSettings(%s, %s): start", tenantID, name)
	state, err := getOptionalBlockAsMap(d, "load_balancer")
	if err != nil || state == nil {
		return err
	}

	// Get any load balancer settings from the user.
	settings := &duplosdk.AgnosticLbSettings{
		Aws: &duplosdk.AgnosticLbSettingsAws{},
	}
	haveSettings := false

	if v, ok := state["enable_access_logs"]; ok && v != nil {
		enableAccessLogs := v.(bool)
		settings.EnableAccessLogs = &enableAccessLogs
		haveSettings = true
	}
	if v, ok := state["http_to_https_redirect"]; ok && v != nil {
		enableHttpToHttpsRedirect := v.(bool)
		settings.EnableHttpToHttpsRedirect = &enableHttpToHttpsRedirect
		haveSettings = true
	}
	if v, ok := state["drop_invalid_headers"]; ok && v != nil {
		settings.Aws.DropInvalidHeaders = v.(bool)
		haveSettings = true
	}
	if v, ok := state["idle_timeout"]; ok && v != nil {
		settings.Timeout = v.(int)
		haveSettings = true
	}
	if v, ok := state["webaclid"]; ok && v != nil {
		securityPolicyID := v.(string)
		settings.SecurityPolicyId = &securityPolicyID
		haveSettings = true
	}

	// If we have load balancer settings, apply them.
	if haveSettings {
		log.Printf("[TRACE] LB settings found.")
		var details *duplosdk.DuploAwsLbDetailsInService
		details, err := retryFetchLBDetails(6, time.Duration(20)*time.Second, c, tenantID, name)
		if err != nil {
			return err
		}

		if details != nil && details.LoadBalancerArn != "" {
			log.Printf("[TRACE] LB details found.")
			loadBalancerID := base64.URLEncoding.EncodeToString([]byte(details.LoadBalancerArn))
			_, err = c.TenantUpdateLbSettings(tenantID, loadBalancerID, settings)
			if err != nil {
				return err
			}

			// Wait for some time to deal with consistency issues.
			time.Sleep(time.Duration(60) * time.Second)
		}
	}
	log.Printf("[TRACE] updateEcsServiceAwsLbSettings(%s, %s): end", tenantID, name)
	return nil
}

func ecsServiceWaitUntilTargetGroupsReady(d *schema.ResourceData, ctx context.Context, c *duplosdk.Client, tenantId string, ecs *duplosdk.DuploEcsService, timeout time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Pending: []string{"pending"},
		Target:  []string{"ready"},
		Refresh: func() (interface{}, string, error) {
			status := "ready"
			if ecs.LBConfigurations == nil || len(*ecs.LBConfigurations) == 0 {
				return nil, status, nil
			}
			rp, err, targetGroupArns := c.EcsServiceRequiredTargetGroupsCreated(tenantId, ecs)
			if err == nil && rp {
				status = "ready"
				d.Set("target_group_arns", targetGroupArns)
			} else {
				status = "pending"
			}
			return rp, status, err
		},
		// MinTimeout will be 10 sec freq, if times-out forces 30 sec anyway
		PollInterval: 30 * time.Second,
		Timeout:      timeout,
	}
	log.Printf("[DEBUG] ecsServiceWaitUntilTargetGroupsReady(%s, %s)", tenantId, ecs.Name)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}

func flattenCapacityProviderStrategies(duplo *[]duplosdk.DuploEcsServiceCapacityProviderStrategy) []map[string]interface{} {
	s := []map[string]interface{}{}
	for _, v := range *duplo {
		s = append(s, flattenCapacityProviderStrategy(v))
	}
	return s
}

func flattenPlacementStrategies(duplo *[]duplosdk.DuploEcsPlacementStrategy) []map[string]interface{} {
	s := []map[string]interface{}{}
	for _, v := range *duplo {
		s = append(s, flattenPlacementStrategy(v))
	}
	return s
}

func flattenPlacementConstraints(duplo *[]duplosdk.DuploEcsPlacementConstraint) []map[string]interface{} {
	s := []map[string]interface{}{}
	for _, v := range *duplo {
		s = append(s, flattenPlacementConstraint(v))
	}
	return s
}

func flattenCapacityProviderStrategy(duplo duplosdk.DuploEcsServiceCapacityProviderStrategy) map[string]interface{} {
	m := make(map[string]interface{})
	m["base"] = duplo.Base
	m["weight"] = duplo.Weight
	m["capacity_provider"] = duplo.CapacityProvider
	return m
}

func flattenPlacementStrategy(duplo duplosdk.DuploEcsPlacementStrategy) map[string]interface{} {
	m := make(map[string]interface{})
	m["type"] = duplo.Type
	m["field"] = duplo.Field
	return m
}

func flattenPlacementConstraint(duplo duplosdk.DuploEcsPlacementConstraint) map[string]interface{} {
	m := make(map[string]interface{})
	m["type"] = duplo.Type
	m["expression"] = duplo.Expression
	return m
}

func expandCapacityProviderStrategies(lst []interface{}) *[]duplosdk.DuploEcsServiceCapacityProviderStrategy {
	items := make([]duplosdk.DuploEcsServiceCapacityProviderStrategy, 0, len(lst))
	for _, v := range lst {
		items = append(items, expandCapacityProviderStrategy(v.(map[string]interface{})))
	}
	return &items
}

func expandCapacityProviderStrategy(m map[string]interface{}) duplosdk.DuploEcsServiceCapacityProviderStrategy {
	return duplosdk.DuploEcsServiceCapacityProviderStrategy{
		Base:             m["base"].(int),
		Weight:           m["weight"].(int),
		CapacityProvider: m["capacity_provider"].(string),
	}
}

func expandPlacementStrategies(lst []interface{}) *[]duplosdk.DuploEcsPlacementStrategy {
	items := make([]duplosdk.DuploEcsPlacementStrategy, 0, len(lst))
	for _, v := range lst {
		m := v.(map[string]interface{})
		items = append(items, duplosdk.DuploEcsPlacementStrategy{
			Type:  m["type"].(string),
			Field: m["field"].(string),
		})
	}
	return &items
}

func expandPlacementConstraint(lst []interface{}) *[]duplosdk.DuploEcsPlacementConstraint {
	items := make([]duplosdk.DuploEcsPlacementConstraint, 0, len(lst))
	for _, v := range lst {
		m := v.(map[string]interface{})
		items = append(items, duplosdk.DuploEcsPlacementConstraint{
			Type:       m["type"].(string),
			Expression: m["expression"].(string),
		})
	}
	return &items
}

func retryFetchLBDetails(attempts int, sleep time.Duration, c *duplosdk.Client, tenantId, name string) (*duplosdk.DuploAwsLbDetailsInService, error) {
	for i := 1; i <= attempts; i++ {
		log.Printf("[DEBUG] retryFetchLBDetails(Current Attempt-%v, Total Attempt-%v, Time Interval In Seconds-%v, Tenant-%s, ECS Name-%s)", i, attempts, sleep, tenantId, name)
		details, err := c.TenantGetLbDetailsInService(tenantId, name)
		if err != nil {
			return nil, err
		}
		if details != nil && details.LoadBalancerArn != "" {
			return details, nil
		}
		time.Sleep(sleep)
	}
	return nil, nil
}
