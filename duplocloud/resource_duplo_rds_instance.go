package duplocloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/duplocloud/terraform-provider-duplocloud/duplosdk"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// DuploRdsInstanceSchema returns a Terraform resource schema for an RDS instance.
func rdsInstanceSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"tenant_id": {
			Description:  "The GUID of the tenant that the RDS instance will be created in.",
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true, //switch tenant
			ValidateFunc: validation.IsUUID,
		},
		"name": {
			Description: "The short name of the RDS instance.  Duplo will add a prefix to the name.  You can retrieve the full name from the `identifier` attribute.",
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
			ValidateFunc: validation.All(
				validation.StringLenBetween(1, 63-MAX_DUPLO_NO_HYPHEN_LENGTH),
				validation.StringMatch(regexp.MustCompile(`^[a-z0-9-]*$`), "Invalid RDS instance name"),
				validation.StringDoesNotMatch(regexp.MustCompile(`-$`), "RDS instance name cannot end with a hyphen"),
				validation.StringDoesNotMatch(regexp.MustCompile(`--`), "RDS instance name cannot contain two hyphens"),
				duplosdk.ValidateRdsNoDoubleDuploPrefix,
				// NOTE: some validations are moot, because Duplo provides a prefix and suffix for the name:
				//
				// - First character must be a letter
				//
				// Because Duplo automatically prefixes names, it is impossible to break any of the rules in the above bulleted list.
			),
		},
		"identifier": {
			Description: "The full name of the RDS instance.",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"arn": {
			Description: "The ARN of the RDS instance.",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"endpoint": {
			Description: "The endpoint of the RDS instance.",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"host": {
			Description: "The DNS hostname of the RDS instance.",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"port": {
			Description: "The listening port of the RDS instance.",
			Type:        schema.TypeInt,
			Computed:    true,
		},
		"master_username": {
			Description:  "The master username of the RDS instance.",
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			ValidateFunc: validation.StringLenBetween(1, 128), // NOTE: further restrictions must wait until creation time
		},
		"master_password": {
			Description: "The master password of the RDS instance.",
			Type:        schema.TypeString,
			Optional:    true,
			Sensitive:   true,
			ValidateFunc: validation.All(
				validation.StringLenBetween(8, 128), // NOTE: further restrictions must wait until creation time
				validation.StringMatch(regexp.MustCompile(`[ -~]`), "RDS passwords must only include printable ASCII characters"),
				validation.StringDoesNotMatch(regexp.MustCompile(`[/"@]`), "RDS passwords must not include '/', '\"', or '@'"),
			),
		},
		"engine": {
			Description: "The numerical index of database engine to use the for the RDS instance.\n" +
				"Should be one of:\n\n" +
				"   - `0` : MySQL\n" +
				"   - `1` : PostgreSQL\n" +
				"   - `2` : MsftSQL-Express\n" +
				"   - `3` : MsftSQL-Standard\n" +
				"   - `8` : Aurora-MySQL\n" +
				"   - `9` : Aurora-PostgreSQL\n" +
				"   - `10` : MsftSQL-Web\n" +
				"   - `13` : DocumentDB\n" +
				"   - `14` : MariaDB\n" +
				"   - `16` : Aurora\n",
			Type:         schema.TypeInt,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validation.IntInSlice([]int{0, 1, 2, 3, 8, 9, 10, 13, 14, 16}),
		},
		"engine_version": {
			Description: "The database engine version to use the for the RDS instance.\n" +
				"If you don't know the available engine versions for your RDS instance, you can use the [AWS CLI](https://docs.aws.amazon.com/cli/latest/reference/rds/describe-db-engine-versions.html) to retrieve a list.",
			Type:     schema.TypeString,
			Optional: true,
			Computed: true,
			ForceNew: true,
		},
		"snapshot_id": {
			Description:   "A database snapshot to initialize the RDS instance from, at launch.",
			Type:          schema.TypeString,
			Optional:      true,
			ForceNew:      true,
			ConflictsWith: []string{"master_username"},
		},
		"db_subnet_group_name": {
			Description: "Name of DB subnet group. DB instance will be created in the VPC associated with the DB subnet group.",
			Type:        schema.TypeString,
			Optional:    true,
			Computed:    true,
		},
		"db_name": {
			Description:      "The name of the database to create when the DB instance is created. This is not applicable for update.",
			Type:             schema.TypeString,
			Optional:         true,
			Computed:         true,
			DiffSuppressFunc: diffSuppressWhenNotCreating,
		},
		"parameter_group_name": {
			Description: "A RDS parameter group name to apply to the RDS instance.",
			Type:        schema.TypeString,
			Optional:    true,
			Computed:    true,
			ValidateFunc: validation.All(
				validation.StringLenBetween(1, 255),
				validation.StringDoesNotMatch(regexp.MustCompile(`-$`), "DB parameter group name cannot end with a hyphen"),
				validation.StringDoesNotMatch(regexp.MustCompile(`--`), "DB parameter group name cannot contain two hyphens"),
			),
			DiffSuppressFunc: diffSuppressDefaultParameterName,
		},
		"cluster_parameter_group_name": {
			Description: "Parameter group associated with this instance's DB Cluster.",
			Type:        schema.TypeString,
			Optional:    true,
			Computed:    true,
			ValidateFunc: validation.All(
				validation.StringLenBetween(1, 255),
				validation.StringDoesNotMatch(regexp.MustCompile(`-$`), "DB parameter group name cannot end with a hyphen"),
				validation.StringDoesNotMatch(regexp.MustCompile(`--`), "DB parameter group name cannot contain two hyphens"),
			),
			//DiffSuppressFunc: diffSuppressWhenNotCreating,
		},
		"store_details_in_secret_manager": {
			Description: "Whether or not to store RDS details in the AWS secrets manager. " +
				"Can be enabled in-place on an existing instance: setting it re-applies the master " +
				"password and moves the credentials into AWS Secrets Manager. It cannot be turned " +
				"off once set; DuploCloud cannot remove the credentials from Secrets Manager.",
			Type:     schema.TypeBool,
			Optional: true,
		},
		"size": {
			Description: "The instance type of the RDS instance.\n" +
				"See AWS documentation for the [available instance types](https://aws.amazon.com/rds/instance-types/)." +
				"Size should be set as db.serverless if rds instamce is created as serverless",
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validation.StringMatch(regexp.MustCompile(`^db\.`), "RDS instance types must start with 'db.'"),
		},
		"storage_type": {
			Description: `Storage type to be used for RDS instance storage.

			|Storage Type  | Performance                        | Throughput            | Descritpion                                                                                                                                                                                                               |
			|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
			| gp2          | 3 IOPS/GB, up to 16K IOPS          | Up to 250 MB/s	    | General-purpose databases, small to medium workloads. 'gp2' provides SSD-based storage with burstable IOPS                                                                                                                |
			| gp3          | 3K to 16K IOPS                     | Up to 1,000 MB/s      | Cost-effective, customizable performance for a wide range of workloads. gp3 offers a more advanced and cost-effective version of gp2. You can provision IOPS and throughput independently of storage size.                |
			| io1          | Up to 256K IOPS                    | Up to 1,000 MB/s      | Mission-critical applications with high IOPS requirements. io1 provides provisioned IOPS, meaning you can define and guarantee IOPS performance levels independently of storage capacity.                                 |
			| standard     | Variable, low IOPS                 | Low and unpredictable | Low-cost, infrequent access, small databases, or test environments. Magnetic storage is the oldest and least performant storage option. It is mainly used for low-cost applications with low performance demands.         |
			| aurora       | Automatic scaling, up to 200K IOPS | Varies                | High-performance, fault-tolerant, distributed storage for Amazon Aurora databases. Aurora uses a unique distributed, fault-tolerant storage system that automatically replicates data across multiple Availability Zones. |
			| aurora-iopt1 | Provisioned IOPS, similar to io1   | Varies                | Aurora databases needing guaranteed, high-performance IOPS. Aurora I/O-Optimized storage offers provisioned IOPS for Aurora clusters that require consistently high performance for critical workloads.                   |
			
			`,
			Type:     schema.TypeString,
			Optional: true,
			Computed: true,
			ForceNew: true,
			ValidateFunc: validation.StringInSlice(
				[]string{"gp2", "gp3", "io1", "standard", "aurora", "aurora-iopt1"},
				false,
			),
		},
		"iops": {
			Description: "The IOPS (Input/Output Operations Per Second) value. Should be specified only if `storage_type` is either io1 or gp3.",
			Type:        schema.TypeInt,
			Optional:    true,
			Computed:    true,
		},
		"allocated_storage": {
			Description: "(Required unless a `snapshot_id` is provided) The allocated storage in gigabytes.\n**Note:** Allocated storage can only be modified after every 6 hours.",
			Type:        schema.TypeInt,
			Optional:    true,
			Computed:    true,
		},
		"encrypt_storage": {
			Description: "Whether or not to encrypt the RDS instance storage.",
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			ForceNew:    true,
		},
		"enable_logging": {
			Description: "Whether or not to enable the RDS instance logging. This setting is not applicable for document db cluster instance.",
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
		},
		"backup_retention_period": {
			Description:  "Specifies backup retention period between 1 and 35 day(s). Default backup retention period is 1 day.",
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      1,
			ValidateFunc: validation.IntBetween(1, 35),
		},
		"multi_az": {
			Description: "Specifies if the RDS instance is multi-AZ.",
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
		},
		"instance_status": {
			Description: "The current status of the RDS instance.",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"deletion_protection": {
			Description: "If the DB instance should have deletion protection enabled." +
				"The database can't be deleted when this value is set to `true`. This setting is not applicable for document db cluster instance.",
			Type:     schema.TypeBool,
			Optional: true,
			Default:  false,
		},
		"kms_key_id": {
			Description: "The globally unique identifier for the key.",
			Type:        schema.TypeString,
			Computed:    true,
			Optional:    true,
		},
		"cluster_identifier": {
			Description: "The RDS Cluster Identifier",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"v2_scaling_configuration": {
			Description: "Serverless v2 scaling configuration specifying the min and max scaling capacity (in ACUs). This configuration is only applicable for serverless instances.",
			Type:        schema.TypeList,
			MaxItems:    1,
			Optional:    true,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"min_capacity": {
						Description: "Specifies min scaling capacity. Set to `0` to enable Aurora Serverless v2 auto-pause (scale to zero) for idle clusters.",
						Type:        schema.TypeFloat,
						Required:    true,
					},
					"max_capacity": {
						Description: "Specifies max scaling capacity.",
						Type:        schema.TypeFloat,
						Required:    true,
					},
					"seconds_until_auto_pause": {
						Description:  "The amount of time, in seconds, the cluster must remain idle — no connections and no database activity while at `min_capacity` — before Aurora Serverless v2 auto-pauses it (scales to zero ACUs). Any activity resets the timer. Only applies when `min_capacity` is `0`. Must be between 300 (5 minutes) and 86400 (24 hours). When omitted, AWS applies its default of 300; the applied value is reflected in state once the backend reports it.",
						Type:         schema.TypeInt,
						Optional:     true,
						Computed:     true,
						ValidateFunc: validation.IntBetween(300, 86400),
					},
				},
			},
		},
		"skip_final_snapshot": {
			Description: "If the final snapshot should be taken." +
				" When set to true, the final snapshot will not be taken when the resource is deleted.",
			Type:     schema.TypeBool,
			Optional: true,
			Default:  false,
		},
		"enable_iam_auth": {
			Description: "Whether or not to enable the RDS IAM authentication. This setting can be modified after instance creation.",
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
		},
		"enhanced_monitoring": {
			Description:  "Interval to capture metrics in real time for the operating system (OS) that your Amazon RDS DB instance runs on.",
			Type:         schema.TypeInt,
			Optional:     true,
			ValidateFunc: validation.IntInSlice([]int{0, 1, 5, 10, 15, 30, 60}),
		},
		"performance_insights": {
			Description:      "Amazon RDS Performance Insights is a database performance tuning and monitoring feature that helps you quickly assess the load on your database, and determine when and where to take action. Perfomance Insights get apply when enable is set to true.",
			Type:             schema.TypeList,
			MaxItems:         1,
			Optional:         true,
			DiffSuppressFunc: suppressIfPerformanceInsightsDisabled,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"enabled": {
						Description: "Turn on or off Performance Insights",
						Type:        schema.TypeBool,
						Optional:    true,
						Default:     false,
					},
					"kms_key_id": {
						Description:      "Specify ARN for the KMS key to encrypt Performance Insights data.",
						Type:             schema.TypeString,
						Optional:         true,
						Computed:         true,
						DiffSuppressFunc: suppressKmsIfPerformanceInsightsDisabled,
					},
					"retention_period": {
						Description: "Specify retention period in Days. Valid values are 7, 731 (2 years) or a multiple of 31. For Document DB retention period is 7",
						Type:        schema.TypeInt,
						Optional:    true,
						Default:     7,
						ValidateFunc: validation.Any(
							validation.IntInSlice([]int{7, 731}),
							validation.IntDivisibleBy(31),
						),
						DiffSuppressFunc: suppressRetentionPeriodIfPerformanceInsightsDisabled,
					},
				},
			},
		},
		"availability_zone": {
			Description: "Specify a valid Availability Zone for the RDS primary instance" +
				" (when Multi-AZ is disabled) or for the Aurora writer instance." +
				" e.g. us-west-2a",
			Type:     schema.TypeString,
			Computed: true,
			Optional: true,
			ForceNew: true,
		},
		"auto_minor_version_upgrade": {
			Description: "Enable or disable auto minor version upgrade. This attribute is ignored for DocumentDB (engine 13) — AWS manages minor version upgrades for DocumentDB and this setting has no effect.",
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			DiffSuppressFunc: func(k, old, new string, d *schema.ResourceData) bool {
				return d.Get("engine").(int) == RDS_DOCUMENT_DB_ENGINE
			},
		},
		"storage_autoscaling": {
			Optional: true,
			Computed: true,
			MaxItems: 1,
			Type:     schema.TypeList,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"enable": {
						Description: "Whether to enable storage autoscaling for the RDS instance. When enabled, the storage size can automatically increase up to the specified max_allocated_storage.",
						Optional:    true,
						Computed:    true,
						Type:        schema.TypeBool,
					},
					"max_allocated_storage": {
						Description: "The upper limit, in gibibytes (GiB), to which Amazon RDS can automatically scale the storage of the DB instance when autoscaling is enabled.",
						Optional:    true,
						Computed:    true,
						Type:        schema.TypeInt,
					},
				},
			},
		},
	}
}

// SCHEMA for resource crud
func resourceDuploRdsInstance() *schema.Resource {
	return &schema.Resource{
		Description: "The `duplocloud_rds_instance` resource in DuploCloud manages the lifecycle of an RDS (Relational Database Service) instance within a cloud environment. It allows you to define, provision, and maintain database instances with customizable configurations, such as engine type, storage, and instance class, all within DuploCloud's automated infrastructure management.",

		ReadContext:   resourceDuploRdsInstanceRead,
		CreateContext: resourceDuploRdsInstanceCreate,
		UpdateContext: resourceDuploRdsInstanceUpdate,
		DeleteContext: resourceDuploRdsInstanceDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(70 * time.Minute),
			Update: schema.DefaultTimeout(70 * time.Minute),
			Delete: schema.DefaultTimeout(70 * time.Minute),
		},
		Schema:        rdsInstanceSchema(),
		CustomizeDiff: customdiff.All(validateRDSParameters, validateRDSGroupParameters, validateStoreDetailsInSecretManager),
	}
}

// READ resource
func resourceDuploRdsInstanceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[TRACE] resourceDuploRdsInstanceRead ******** start")

	// Get the object from Duplo, detecting a missing object
	c := m.(*duplosdk.Client)

	duplo, err := c.RdsInstanceGet(d.Id())
	if err != nil {
		if err.Status() == 404 {
			log.Printf("[TRACE] resourceDuploRdsInstanceRead(%s): object not found", d.Id())
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}
	if duplo == nil {
		d.SetId("")
		return nil
	}
	if isAuroraDB(d) {
		clust, err := c.DescribeRdsCluster(d.Id())
		if err != nil {
			d.SetId("")
			return diag.Errorf("%s", err.Error())
		}
		duplo.DeletionProtection = clust.DeleteProtection
		// Do not override AutoMinorVersionUpgrade with the cluster-level value.
		// The cluster-level field is a derived aggregate: AWS sets it to false
		// if any instance in the cluster has it disabled. It does not represent
		// the writer's own setting, so using it here caused spurious drift
		// (DUPLO-42415).
	}
	d.SetId(fmt.Sprintf("v2/subscriptions/%s/RDSDBInstance/%s", duplo.TenantID, duplo.Name))
	// Convert the object into Terraform resource data
	jo := rdsInstanceToState(duplo, d)
	for key, val := range jo {
		d.Set(key, val) //jo[key])
	}

	log.Printf("[TRACE] resourceDuploRdsInstanceRead ******** end")
	return nil
}

// CREATE resource
func resourceDuploRdsInstanceCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[TRACE] resourceDuploRdsInstanceCreate ******** start")

	// Convert the Terraform resource data into a Duplo object
	duplo, err := rdsInstanceFromState(d)
	if err != nil {
		return diag.Errorf("Internal error: %s", err)
	}

	// Populate the identifier field, and determine some other fields
	duplo.Identifier = duplo.Name
	tenantID := d.Get("tenant_id").(string)
	id := fmt.Sprintf("v2/subscriptions/%s/RDSDBInstance/%s", tenantID, duplo.Name)

	// Validate the RDS instance.
	errors := validateRdsInstance(duplo)
	if len(errors) > 0 {
		return errorsToDiagnostics(fmt.Sprintf("Cannot create RDS DB instance: %s: ", id), errors)
	}

	// Post the object to Duplo
	c := m.(*duplosdk.Client)
	_, err = c.RdsInstanceCreate(tenantID, duplo)
	if err != nil {
		return diag.Errorf("Error creating RDS DB instance '%s': %s", id, err)
	}
	d.SetId(id)

	// Wait up to 60 seconds for Duplo to be able to return the instance details.
	diags := waitForResourceToBePresentAfterCreate(ctx, d, "RDS DB instance", id, func() (interface{}, duplosdk.ClientError) {
		return c.RdsInstanceGet(id)
	})
	if diags != nil {
		return diags
	}

	// Wait for the instance to become available.
	err = rdsInstanceWaitUntilAvailable(ctx, c, id, d.Timeout("create"))
	if err != nil {
		return diag.Errorf("Error waiting for RDS DB instance '%s' to be available: %s", id, err)
	}

	createdRds, err := c.RdsInstanceGet(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	identifier := createdRds.Identifier

	if d.HasChange("enhanced_monitoring") {
		val := d.Get("enhanced_monitoring").(int)
		err = c.RdsUpdateMonitoringInterval(tenantID, duplosdk.DuploMonitoringInterval{
			DBInstanceIdentifier: identifier,
			ApplyImmediately:     true,
			MonitoringInterval:   val,
		})
		if err != nil {
			return diag.FromErr(err)
		}
		err = rdsInstanceSyncMonitoringInterval(ctx, c, id, d.Timeout("create"), val)
		if err != nil {
			return diag.Errorf("Error waiting for RDS DB instance '%s' to update enhanced monitoring level: %s", id, err.Error())

		}

	}

	if d.HasChange("performance_insights") {
		pI := expandPerformanceInsight(d)
		if pI != nil && duplo.Engine == RDS_DOCUMENT_DB_ENGINE {
			obj := enablePerformanceInstanceObject(pI)
			obj.DBInstanceIdentifier = identifier
			insightErr := c.UpdateDBInstancePerformanceInsight(tenantID, obj)
			if insightErr != nil {
				return diag.FromErr(insightErr)

			}
			err = performanceInsightsWaitUntilEnabled(ctx, c, id)
			if err != nil {
				return diag.Errorf("Error waiting for RDS DB instance  '%s' performance insights : %s", id, err)
			}

		}
	}
	if d.HasChange("deletion_protection") || d.HasChange("skip_final_snapshot") {
		skipFinalSnapshot := d.Get("skip_final_snapshot").(bool)
		deleteProtection := new(bool)

		if isDeleteProtectionSupported(d) {
			log.Printf("[DEBUG] Updating delete protection settings to '%t' for db instance '%s'.", d.Get("deletion_protection").(bool), d.Get("identifier").(string))
			*deleteProtection = d.Get("deletion_protection").(bool)
		}

		if isAuroraDB(d) {
			obj := duplosdk.DuploRdsUpdateCluster{
				DBClusterIdentifier: identifier + "-cluster",
				DeletionProtection:  deleteProtection,
				SkipFinalSnapshot:   skipFinalSnapshot,
				ApplyImmediately:    true,
			}

			err = c.UpdateRdsCluster(tenantID, obj)
		} else {
			obj := duplosdk.DuploRdsUpdateInstance{
				DBInstanceIdentifier: identifier,
				DeletionProtection:   deleteProtection,
				SkipFinalSnapshot:    skipFinalSnapshot,
				ApplyImmediately:     true,
			}

			err = c.UpdateRDSDBInstance(tenantID, obj)
		}

		if err != nil {
			return diag.FromErr(err)
		}

		err = rdsInstanceWaitUntilAvailable(ctx, c, id, d.Timeout("create"))
		if err != nil {
			return diag.Errorf("Error waiting for RDS DB instance '%s' to be available: %s", id, err)
		}

	}

	diags = resourceDuploRdsInstanceRead(ctx, d, m)

	log.Printf("[TRACE] resourceDuploRdsInstanceCreate ******** end")
	return diags
}

func expandPerformanceInsight(d *schema.ResourceData) map[string]interface{} {
	performanceInsight := d.Get("performance_insights").([]interface{})
	if len(performanceInsight) > 0 {
		val := performanceInsight[0].(map[string]interface{})
		if val["enabled"].(bool) {
			return val
		}
	}
	return nil
}

// UPDATE resource
func resourceDuploRdsInstanceUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var err error

	c := m.(*duplosdk.Client)
	tenantID := d.Get("tenant_id").(string)
	id := d.Id()

	size := d.Get("size").(string)
	if d.HasChange("v2_scaling_configuration") && size == "db.serverless" {
		// Request Aurora serverless V2 instance-size change
		if v, ok := d.GetOk("v2_scaling_configuration"); ok {
			log.Printf("[TRACE] DuploRdsModifyAuroraV2ServerlessInstanceSize ******** start")
			err = c.RdsModifyAuroraV2ServerlessInstanceSize(tenantID, duplosdk.DuploRdsModifyAuroraV2ServerlessInstanceSize{
				Identifier:             d.Get("identifier").(string),
				ClusterIdentifier:      d.Get("identifier").(string) + "-cluster",
				SizeEx:                 size,
				ApplyImmediately:       true,
				V2ScalingConfiguration: expandV2ScalingConfiguration(v.([]interface{})),
			})
		}

		if err != nil {
			return diag.FromErr(err)
		}

		// Wait for the instance to become available.
		err = rdsInstanceWaitUntilAvailable(ctx, c, id, d.Timeout("update"))
		if err != nil {
			return diag.Errorf("Error waiting for RDS DB instance '%s' to be unavailable: %s", id, err)
		}

	}

	if d.HasChange("parameter_group_name") || d.HasChange("cluster_parameter_group_name") {
		req := duplosdk.DuploRdsUpdatePayload{}
		if v, ok := d.GetOk("parameter_group_name"); ok {
			req.DbParameterGroupName = v.(string)
		}
		if v, ok := d.GetOk("cluster_parameter_group_name"); ok {
			req.ClusterParameterGroupName = v.(string)
		}
		identifier := d.Get("identifier").(string)
		err := c.RdsInstanceUpdateParameterGroupName(tenantID, identifier, &req)
		if err != nil {
			return diag.FromErr(err)
		}
		// Wait for the instance to become available.
		err = rdsInstanceWaitUntilAvailable(ctx, c, id, d.Timeout("update"))
		if err != nil {
			return diag.Errorf("Error waiting for RDS DB instance '%s' to be unavailable: %s", id, err)
		}
		if req.DbParameterGroupName != "" {
			err = rdsInstanceSyncParameterGroup(ctx, c, id, d.Timeout("update"), req.DbParameterGroupName, "DBPARAM")
			if err != nil {
				return diag.Errorf("Error waiting for RDS DB instance '%s' to update db parameter group name: %s", id, err.Error())

			}
		}
		if req.ClusterParameterGroupName != "" {
			err = rdsInstanceSyncParameterGroup(ctx, c, id, d.Timeout("update"), req.ClusterParameterGroupName, "CLUSTERPARAM")
			if err != nil {
				return diag.Errorf("Error waiting for RDS DB instance '%s' to update cluster parameter group name: %s", id, err.Error())

			}

		}
	}
	// Request the password / secret-manager change in Duplo.
	//
	// The backend's changePassword endpoint both resets the master password and
	// persists store_details_in_secret_manager (via StorePassword): it stores the
	// credentials in AWS Secrets Manager when StorePassword is true and records the
	// flag on the instance. A change to either field is therefore applied through the
	// same call, and StorePassword carries the user's store_details_in_secret_manager
	// value rather than an unconditional true.
	if d.HasChange("master_password") || d.HasChange("store_details_in_secret_manager") {
		snapshotID := d.Get("snapshot_id").(string)
		masterPassword := d.Get("master_password").(string)
		storeDetailsInSecretManager := d.Get("store_details_in_secret_manager").(bool)

		// A password is required to drive this endpoint; it is unusable when unset
		// or when it is the placeholder supplied for a snapshot restore. A
		// store_details_in_secret_manager change that reaches this point with no
		// usable password should already have been rejected at plan time by
		// validateStoreDetailsInSecretManager; log a diagnostic as a backstop.
		if masterPasswordIsUsable(masterPassword, snapshotID) {
			err = c.RdsInstanceChangePassword(tenantID, duplosdk.DuploRdsInstancePasswordChange{
				Identifier:     d.Get("identifier").(string),
				MasterPassword: masterPassword,
				StorePassword:  storeDetailsInSecretManager,
			})
			if err != nil {
				return diag.FromErr(err)
			}
		} else if d.HasChange("store_details_in_secret_manager") {
			log.Printf("[WARN] resourceDuploRdsInstanceUpdate: store_details_in_secret_manager changed for %s but no usable master_password is available; skipping changePassword so the flag was not persisted (plan-time validation should have blocked this)", id)
		}
	}

	identifier := d.Get("identifier").(string)
	updateLogging := d.HasChange("enable_logging")
	updateSize := d.HasChange("size")
	if updateLogging || updateSize {
		uploadDuploObject := new(duplosdk.DuploRdsUpdatePayload)
		if updateLogging {
			enableLogging := new(bool)
			*enableLogging = d.Get("enable_logging").(bool)
			uploadDuploObject.EnableLogging = enableLogging

			log.Printf("[TRACE] Updating enable_logging to: '%v' for db instance '%s'.", enableLogging, identifier)
		}

		if updateSize {
			size := d.Get("size").(string)
			uploadDuploObject.SizeEx = size

			log.Printf("[TRACE] Updating size to: '%s' for db instance '%s'.", size, identifier)
		}

		err = c.RdsInstanceChangeSizeOrEnableLogging(tenantID, identifier, uploadDuploObject)

		if err != nil {
			return diag.FromErr(err)
		}
		_ = rdsInstanceWaitUntilUnavailable(ctx, c, id, d.Timeout("update"))

		// Wait for the instance to become available.
		err = rdsInstanceWaitUntilAvailable(ctx, c, id, d.Timeout("update"))
		if err != nil {
			return diag.Errorf("Error waiting for RDS DB instance '%s' to be available: %s", id, err)
		}
	}

	if d.HasChange("backup_retention_period") || d.HasChange("deletion_protection") ||
		d.HasChange("skip_final_snapshot") {
		backupRetentionPeriod := d.Get("backup_retention_period").(int)
		skipFinalSnapshot := d.Get("skip_final_snapshot").(bool)
		deleteProtection := new(bool)

		if isDeleteProtectionSupported(d) {
			log.Printf("[DEBUG] Updating delete protection settings to '%t' for db instance '%s'.", d.Get("deletion_protection").(bool), d.Get("identifier").(string))
			*deleteProtection = d.Get("deletion_protection").(bool)
		}

		if isAuroraDB(d) {
			obj := duplosdk.DuploRdsUpdateCluster{
				DBClusterIdentifier:   identifier + "-cluster",
				BackupRetentionPeriod: backupRetentionPeriod,
				DeletionProtection:    deleteProtection,
				SkipFinalSnapshot:     skipFinalSnapshot,
				ApplyImmediately:      true,
			}
			err = c.UpdateRdsCluster(tenantID, obj)
		} else {
			obj := duplosdk.DuploRdsUpdateInstance{
				DBInstanceIdentifier:  identifier,
				BackupRetentionPeriod: backupRetentionPeriod,
				DeletionProtection:    deleteProtection,
				SkipFinalSnapshot:     skipFinalSnapshot,
			}
			err = c.UpdateRDSDBInstance(tenantID, obj)

		}
		if err != nil {
			return diag.FromErr(err)
		}
	}

	if d.HasChange("enhanced_monitoring") {
		val := d.Get("enhanced_monitoring").(int)
		err = c.RdsUpdateMonitoringInterval(tenantID, duplosdk.DuploMonitoringInterval{
			DBInstanceIdentifier: identifier,
			ApplyImmediately:     true,
			MonitoringInterval:   val,
		})
		if err != nil {
			return diag.FromErr(err)
		}
	}

	if d.HasChange("performance_insights") {
		obj := duplosdk.DuploRdsUpdatePerformanceInsights{}
		pI := expandPerformanceInsight(d)
		if pI != nil {
			obj = enablePerformanceInstanceObject(pI)

		} else {
			disable := duplosdk.PerformanceInsightDisable{
				EnablePerformanceInsights: false,
			}
			obj.Disable = &disable
		}
		obj.DBInstanceIdentifier = identifier
		if isAuroraDB(d) {
			obj.DBInstanceIdentifier = identifier + "-cluster"
			insightErr := c.UpdateDBClusterPerformanceInsight(tenantID, obj)
			if insightErr != nil {
				return diag.FromErr(insightErr)

			}
		} else {
			insightErr := c.UpdateDBInstancePerformanceInsight(tenantID, obj)
			if insightErr != nil {
				return diag.FromErr(insightErr)

			}
		}
	}

	if d.HasChange("auto_minor_version_upgrade") || d.HasChange("enable_iam_auth") {
		val := d.Get("auto_minor_version_upgrade").(bool)
		iamauth := d.Get("enable_iam_auth").(bool)
		if !isAuroraDB(d) {
			obj := duplosdk.DuploRdsUpdatePayload{}
			obj.AutoMinorVersionUpgrade = &val
			obj.EnableIamAuth = iamauth
			cErr := c.UpdateRDSDBInstanceAutoMinorUpgrade(tenantID, identifier, obj)
			if cErr != nil {
				return diag.FromErr(cErr)
			}
		} else {
			obj := duplosdk.DuploRdsUpdateCluster{
				DBClusterIdentifier:     identifier + "-cluster",
				ApplyImmediately:        true,
				AutoMinorVersionUpgrade: &val,
				EnableIamAuth:           iamauth,
			}
			err := c.UpdateRdsCluster(tenantID, obj)
			if err != nil {
				return diag.FromErr(err)
			}
		}
	}

	if d.HasChange("storage_autoscaling") {
		enableAutoscaling := d.Get("storage_autoscaling.0.enable").(bool)
		maxStorage := d.Get("storage_autoscaling.0.max_allocated_storage").(int)

		if !enableAutoscaling {
			allocatedStorage := d.Get("allocated_storage").(int)
			maxStorage = allocatedStorage
		}

		obj := duplosdk.DuploRDSStorageAutoScalling{
			IsAutoScalingEnabled: enableAutoscaling,
			MaxAllocatedStorage:  maxStorage,
			ApplyImmediately:     true,
		}
		cerr := c.UpdateRDSDBInstanceStorageAutoScalling(tenantID, identifier, obj)
		if cerr != nil {
			return diag.FromErr(cerr)
		}
	}
	// Wait for the instance to become unavailable - but continue on if we timeout, without any errors raised.
	_ = rdsInstanceWaitUntilUnavailable(ctx, c, id, 150*time.Second)

	// Wait for the instance to become available.
	err = rdsInstanceWaitUntilAvailable(ctx, c, id, d.Timeout("update"))
	if err != nil {
		return diag.Errorf("Error waiting for RDS DB instance '%s' to be available: %s", id, err)
	}

	time.Sleep(2 * time.Minute) //sleeping to sync with Backend, backend has delay even after state of rds is available
	diags := resourceDuploRdsInstanceRead(ctx, d, m)

	log.Printf("[TRACE] resourceDuploRdsInstanceUpdate ******** end")
	return diags

}

// DELETE resource
func resourceDuploRdsInstanceDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[TRACE] resourceDuploRdsInstanceDelete ******** start")

	// Delete the object from Duplo
	c := m.(*duplosdk.Client)
	id := d.Id()
	duplo, _ := c.RdsInstanceGet(d.Id())
	if duplo.IsGlobalClusterMember {
		idParts := strings.SplitN(id, "/", 5)
		tenantId := idParts[2]
		identifier := d.Get("cluster_identifier").(string)
		region := duplo.AvailabilityZone[:len(duplo.AvailabilityZone)-1]
		clientErr := c.DisassociateRDSDRegionalCluster(tenantId, identifier, region)
		if clientErr != nil {
			if clientErr.Status() == 404 {
				return nil
			}
			return diag.Errorf("Unable to dissassociate secondary cluster from - (Tenant: %s,  Cluster: %s, Region: %s) : %s", tenantId, identifier, region, clientErr)
		}

	}
	_, err := c.RdsInstanceDelete(d.Id())
	if err != nil {
		if err.Status() == 404 {
			log.Printf("[TRACE] resourceDuploRdsInstanceDelete(%s): object not found", id)
			return nil
		}
		return diag.FromErr(err)
	}
	diags := waitForResourceToBeMissingAfterDelete(ctx, d, "RDS DB instance", id, func() (interface{}, duplosdk.ClientError) {
		return c.RdsInstanceGet(id)
	})

	// Wait 1 more minute to deal with consistency issues.
	if diags == nil {
		time.Sleep(time.Minute)
	}

	log.Printf("[TRACE] resourceDuploRdsInstanceDelete ******** end")
	return diags
}

// RdsInstanceWaitUntilAvailable waits until an RDS instance is available.
//
// It should be usable both post-creation and post-modification.
func rdsInstanceWaitUntilAvailable(ctx context.Context, c *duplosdk.Client, id string, timeout time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Pending: []string{
			"processing", "backing-up", "backtracking", "configuring-enhanced-monitoring", "configuring-iam-database-auth", "configuring-log-exports", "creating",
			"maintenance", "modifying", "moving-to-vpc", "rebooting", "renaming",
			"resetting-master-credentials", "starting", "stopping", "storage-optimization", "upgrading", "failed", "submitted",
		},
		Target:       []string{"available"},
		MinTimeout:   10 * time.Second,
		PollInterval: 30 * time.Second,
		Timeout:      timeout,
		Refresh: func() (interface{}, string, error) {
			resp, err := c.RdsInstanceGet(id)
			if err != nil {
				return 0, "", err
			}
			if resp.InstanceStatus == "" {
				resp.InstanceStatus = "processing"
			}
			return resp, resp.InstanceStatus, nil
		},
	}
	log.Printf("[DEBUG] RdsInstanceWaitUntilAvailable (%s)", id)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}

// RdsInstanceWaitUntilUnavailable waits until an RDS instance is unavailable.
//
// It should be usable post-modification.
func rdsInstanceWaitUntilUnavailable(ctx context.Context, c *duplosdk.Client, id string, timeout time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Target: []string{
			"processing", "backing-up", "backtracking", "configuring-enhanced-monitoring", "configuring-iam-database-auth", "configuring-log-exports", "creating",
			"maintenance", "modifying", "moving-to-vpc", "rebooting", "renaming",
			"resetting-master-credentials", "starting", "stopping", "storage-optimization", "upgrading",
		},
		Pending:      []string{"available"},
		MinTimeout:   10 * time.Second,
		PollInterval: 30 * time.Second,
		Timeout:      timeout,
		Refresh: func() (interface{}, string, error) {
			resp, err := c.RdsInstanceGet(id)
			if err != nil {
				return 0, "", err
			}
			if resp.InstanceStatus == "" {
				resp.InstanceStatus = "available"
			}
			return resp, resp.InstanceStatus, nil
		},
	}
	log.Printf("[DEBUG] RdsInstanceWaitUntilUnavailable (%s)", id)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}

/*************************************************
 * DATA CONVERSIONS to/from duplo/terraform
 */

// RdsInstanceFromState converts resource data respresenting an RDS instance to a Duplo SDK object.
func rdsInstanceFromState(d *schema.ResourceData) (*duplosdk.DuploRdsInstance, error) {
	duploObject := new(duplosdk.DuploRdsInstance)

	// First, convert things into simple scalars
	duploObject.Name = d.Get("name").(string)
	duploObject.Identifier = d.Get("identifier").(string)
	duploObject.Arn = d.Get("arn").(string)
	duploObject.Endpoint = d.Get("endpoint").(string)
	duploObject.MasterUsername = d.Get("master_username").(string)
	duploObject.MasterPassword = d.Get("master_password").(string)
	duploObject.Engine = d.Get("engine").(int)
	duploObject.EngineVersion = d.Get("engine_version").(string)
	duploObject.AvailabilityZone = d.Get("availability_zone").(string)
	duploObject.SnapshotID = d.Get("snapshot_id").(string)
	if isOnlyClusterGroupParameterSupportDb(duploObject.Engine) {
		duploObject.ClusterParameterGroupName = d.Get("cluster_parameter_group_name").(string)

	} else if isClusterGroupParameterSupportDb(duploObject.Engine) {
		duploObject.ClusterParameterGroupName = d.Get("cluster_parameter_group_name").(string)
		duploObject.DBParameterGroupName = d.Get("parameter_group_name").(string)
	} else {
		duploObject.DBParameterGroupName = d.Get("parameter_group_name").(string)
	}
	duploObject.DBSubnetGroupName = d.Get("db_subnet_group_name").(string)
	duploObject.Cloud = 0 // AWS
	duploObject.SizeEx = d.Get("size").(string)
	duploObject.EncryptStorage = d.Get("encrypt_storage").(bool)
	duploObject.StorageType = d.Get("storage_type").(string)
	duploObject.Iops = d.Get("iops").(int)
	duploObject.AllocatedStorage = d.Get("allocated_storage").(int)
	duploObject.EncryptionKmsKeyId = d.Get("kms_key_id").(string)
	duploObject.EnableLogging = d.Get("enable_logging").(bool)
	duploObject.BackupRetentionPeriod = d.Get("backup_retention_period").(int)
	duploObject.MultiAZ = d.Get("multi_az").(bool)
	duploObject.InstanceStatus = d.Get("instance_status").(string)
	duploObject.SkipFinalSnapshot = d.Get("skip_final_snapshot").(bool)
	duploObject.StoreDetailsInSecretManager = d.Get("store_details_in_secret_manager").(bool)
	duploObject.EnableIamAuth = d.Get("enable_iam_auth").(bool)
	duploObject.AutoMinorVersionUpgrade = d.Get("auto_minor_version_upgrade").(bool)
	if v, ok := d.GetOk("v2_scaling_configuration"); ok {
		duploObject.V2ScalingConfiguration = expandV2ScalingConfiguration(v.([]interface{}))
	}
	if duploObject.SizeEx == "db.serverless" && duploObject.V2ScalingConfiguration == nil {
		return nil, errors.New("v2_scaling_configuration: min_capacity and max_capacity must be provided")
	}
	if duploObject.MultiAZ && duploObject.AvailabilityZone != "" {
		return nil, errors.New("multi_az and availability_zone can not be set together")
	}
	duploObject.DatabaseName = d.Get("db_name").(string)
	pI := expandPerformanceInsight(d)
	if pI != nil && d.Get("engine").(int) != RDS_DOCUMENT_DB_ENGINE {

		period := pI["retention_period"].(int)
		kmsid := pI["kms_key_id"].(string)
		duploObject.EnablePerformanceInsights = pI["enabled"].(bool)
		duploObject.PerformanceInsightsRetentionPeriod = period
		duploObject.PerformanceInsightsKMSKeyId = kmsid

	}

	duploObject.IsAutoScalingEnabled = d.Get("storage_autoscaling.0.enable").(bool)
	if duploObject.IsAutoScalingEnabled {
		duploObject.MaxAllocatedStorage = d.Get("storage_autoscaling.0.max_allocated_storage").(int)
	}

	return duploObject, nil
}

func expandV2ScalingConfiguration(cfg []interface{}) *duplosdk.V2ScalingConfiguration {
	if len(cfg) < 1 || cfg[0] == nil {
		return nil
	}
	out := &duplosdk.V2ScalingConfiguration{}
	m := cfg[0].(map[string]interface{})
	if v, ok := m["min_capacity"]; ok {
		out.MinCapacity = v.(float64)
	}
	if v, ok := m["max_capacity"]; ok {
		out.MaxCapacity = v.(float64)
	}
	if v, ok := m["seconds_until_auto_pause"]; ok {
		out.SecondsUntilAutoPause = v.(int)
	}
	// Auto-pause only applies at min_capacity 0. seconds_until_auto_pause is
	// Computed, so when the user omits it the plan carries the prior state value
	// forward; with a nonzero min_capacity that leftover must not reach the API
	// (an explicitly configured value is already rejected at plan time). The
	// zero value is dropped from the request via omitempty.
	if out.MinCapacity != 0 {
		out.SecondsUntilAutoPause = 0
	}
	// max_capacity is always required for a serverless v2 config, so a zero value
	// means the block was not populated. min_capacity may legitimately be 0
	// (auto-pause / scale-to-zero), so it must not be treated as "unset".
	if out.MaxCapacity == 0 {
		return nil
	}
	return out
}

// RdsInstanceToState converts a Duplo SDK object representing an RDS instance to terraform resource data.
func rdsInstanceToState(duploObject *duplosdk.DuploRdsInstance, d *schema.ResourceData) map[string]interface{} {
	if duploObject == nil {
		return nil
	}
	jsonData, _ := json.Marshal(duploObject)
	log.Printf("[TRACE] duplo-RdsInstanceToState ******** 1: INPUT <= %s ", jsonData)

	jo := make(map[string]interface{})

	// First, convert things into simple scalars
	jo["tenant_id"] = duploObject.TenantID
	jo["name"] = duploObject.Name
	jo["identifier"] = duploObject.Identifier
	jo["arn"] = duploObject.Arn
	jo["endpoint"] = duploObject.Endpoint
	jo["deletion_protection"] = duploObject.DeletionProtection
	jo["enhanced_monitoring"] = duploObject.MonitoringInterval
	clusterIdentifier := duploObject.ClusterIdentifier
	if len(clusterIdentifier) == 0 {
		clusterIdentifier = duploObject.Identifier
	}
	jo["cluster_identifier"] = clusterIdentifier

	if duploObject.Endpoint != "" {
		uriParts := strings.SplitN(duploObject.Endpoint, ":", 2)
		jo["host"] = uriParts[0]
		if len(uriParts) == 2 {
			jo["port"], _ = strconv.Atoi(uriParts[1])
		}
	}
	jo["master_username"] = duploObject.MasterUsername

	// master_password is set at the end of this function, after the TRACE log, so the secret never
	// reaches it. See the comment there.
	jo["engine"] = duploObject.Engine
	jo["engine_version"] = duploObject.EngineVersion
	jo["availability_zone"] = duploObject.AvailabilityZone
	jo["snapshot_id"] = duploObject.SnapshotID
	if duploObject.Engine != 13 {
		jo["parameter_group_name"] = duploObject.DBParameterGroupName
	}
	jo["cluster_parameter_group_name"] = duploObject.ClusterParameterGroupName
	jo["db_subnet_group_name"] = duploObject.DBSubnetGroupName
	jo["size"] = duploObject.SizeEx
	jo["encrypt_storage"] = duploObject.EncryptStorage
	jo["storage_type"] = duploObject.StorageType
	jo["iops"] = duploObject.Iops
	jo["allocated_storage"] = duploObject.AllocatedStorage
	jo["kms_key_id"] = duploObject.EncryptionKmsKeyId
	jo["enable_logging"] = duploObject.EnableLogging
	jo["backup_retention_period"] = duploObject.BackupRetentionPeriod
	jo["multi_az"] = duploObject.MultiAZ
	jo["instance_status"] = duploObject.InstanceStatus
	jo["skip_final_snapshot"] = duploObject.SkipFinalSnapshot
	jo["store_details_in_secret_manager"] = duploObject.StoreDetailsInSecretManager
	jo["enable_iam_auth"] = duploObject.EnableIamAuth
	if duploObject.V2ScalingConfiguration != nil && duploObject.V2ScalingConfiguration.MaxCapacity != 0 && duploObject.SizeEx == "db.serverless" {
		v2 := map[string]interface{}{
			"min_capacity": duploObject.V2ScalingConfiguration.MinCapacity,
			"max_capacity": duploObject.V2ScalingConfiguration.MaxCapacity,
		}
		// The backend does not yet echo SecondsUntilAutoPause back on reads (see
		// DUPLO-43331). Only overwrite state when the API returns a real value;
		// otherwise preserve the configured value to avoid spurious drift.
		if duploObject.V2ScalingConfiguration.SecondsUntilAutoPause != 0 {
			v2["seconds_until_auto_pause"] = duploObject.V2ScalingConfiguration.SecondsUntilAutoPause
		} else if v, ok := d.GetOk("v2_scaling_configuration.0.seconds_until_auto_pause"); ok {
			v2["seconds_until_auto_pause"] = v.(int)
		}
		d.Set("v2_scaling_configuration", []map[string]interface{}{v2})
	}
	jo["enhanced_monitoring"] = duploObject.MonitoringInterval
	jo["db_name"] = duploObject.DatabaseName
	jo["auto_minor_version_upgrade"] = duploObject.AutoMinorVersionUpgrade
	pis := []interface{}{}
	pi := make(map[string]interface{})
	pi["enabled"] = duploObject.EnablePerformanceInsights
	pi["retention_period"] = duploObject.PerformanceInsightsRetentionPeriod
	pi["kms_key_id"] = duploObject.PerformanceInsightsKMSKeyId
	pis = append(pis, pi)
	jo["performance_insights"] = pis
	//	if duploObject.IsAutoScalingEnabled {
	mp := map[string]interface{}{
		"enable":                duploObject.IsAutoScalingEnabled,
		"max_allocated_storage": duploObject.MaxAllocatedStorage,
	}
	jo["storage_autoscaling"] = []interface{}{mp}

	//	}
	jsonData2, _ := json.Marshal(jo)
	log.Printf("[TRACE] duplo-RdsInstanceToState ******** 2: OUTPUT => %s ", string(jsonData2))

	// Set after the log above, deliberately: the line marshals the whole map, so anything in jo at that
	// point is written to the provider log in clear text. The master password must never be.
	//
	// Duplo can be configured to keep the master password only in AWS Secrets Manager, in which case the
	// API returns it empty. Overwriting state with "" would then show a spurious diff on every plan for a
	// config that still carries the real password. Keys absent from this map are never passed to d.Set,
	// so leaving it out preserves whatever state already holds.
	if duploObject.MasterPassword != "" {
		jo["master_password"] = duploObject.MasterPassword
	}

	return jo
}

func validateRdsInstance(duplo *duplosdk.DuploRdsInstance) (errors []error) {
	if duplo.Engine == duplosdk.DUPLO_RDS_ENGINE_POSTGRESQL {

		// PostgreSQL requires shorter usernames.
		if duplo.MasterUsername != "" {
			length := utf8.RuneCountInString(duplo.MasterUsername)
			if length < 1 || length > 63 {
				errors = append(errors, fmt.Errorf("PostgreSQL requires the 'master_username' to be between 1 and 63 characters"))
			}
		}

	} else if duplo.Engine == duplosdk.DUPLO_RDS_ENGINE_MYSQL {

		// MySQL requires shorter usernames and passwords.
		if duplo.MasterUsername != "" {
			length := utf8.RuneCountInString(duplo.MasterUsername)
			if length < 1 || length > 16 {
				errors = append(errors, fmt.Errorf("MySQL requires the 'master_username' to be between 1 and 16 characters"))
			}
		}
		if duplo.MasterPassword != "" {
			length := utf8.RuneCountInString(duplo.MasterPassword)
			if length < 1 || length > 41 {
				errors = append(errors, fmt.Errorf("MySQL requires the 'master_password' to be between 1 and 41 characters"))
			}
		}
	}

	// Multiple databases require the first username character to be a letter.
	if duplosdk.RdsIsMsSQL(duplo.Engine) ||
		duplo.Engine == duplosdk.DUPLO_RDS_ENGINE_MYSQL ||
		duplo.Engine == duplosdk.DUPLO_RDS_ENGINE_POSTGRESQL {
		if duplo.MasterUsername != "" {
			first, _ := utf8.DecodeRuneInString(duplo.MasterUsername)
			if !unicode.IsLetter(first) {
				errors = append(errors, fmt.Errorf("first character of 'master_password' must be a letter for this RDS engine"))
			}
		}
	}

	return
}

func isAuroraDB(d *schema.ResourceData) bool {
	return d.Get("engine").(int) == 8 || d.Get("engine").(int) == 9 || d.Get("engine").(int) == 16
}

func isDeleteProtectionSupported(d *schema.ResourceData) bool {
	// Avoid setting delete protection for document DB
	return d.Get("engine").(int) != RDS_DOCUMENT_DB_ENGINE
}

func isClusterGroupParameterSupportDb(db int) bool {
	clusterDb := map[int]bool{
		8:  true,
		9:  true,
		16: true,
	}
	return clusterDb[db]
}

func isOnlyClusterGroupParameterSupportDb(db int) bool {
	clusterDb := map[int]bool{
		13: true,
	}
	return clusterDb[db]
}

func validateRDSParameters(ctx context.Context, diff *schema.ResourceDiff, m interface{}) error {
	nonsup := map[int]map[string]struct{}{
		14: {
			"db.t2.micro":  {},
			"db.t2.small":  {},
			"db.t3.micro":  {},
			"db.t3.small":  {},
			"db.t4g.micro": {},
			"db.t4g.small": {},
		},
		0: {
			"db.t2.micro":  {},
			"db.t2.small":  {},
			"db.t3.micro":  {},
			"db.t3.small":  {},
			"db.t4g.micro": {},
			"db.t4g.small": {},
		},
		8: {
			"db.t2.micro":  {},
			"db.t2.medium": {},
			"db.t2.small":  {},
			"db.t2.large":  {},
			"db.t3.micro":  {},
			"db.t3.medium": {},
			"db.t3.small":  {},
			"db.t3.large":  {},
			"db.t4g.micro": {},
			"db.t4g.small": {},
		},
	}
	engines := map[int]string{
		0:  "MySQL",
		1:  "PostgreSQL",
		2:  "MsftSQL-Express",
		3:  "MsftSQL-Standard",
		8:  "Aurora-MySQL",
		9:  "Aurora-PostgreSQL",
		10: "MsftSQL-Web",
		13: "DocumentDB",
		14: "MariaDB",
		16: "Aurora",
	}

	eng := diff.Get("engine").(int)
	perf_insights_enabled := false
	perf_insights_configuration_list := diff.Get("performance_insights").([]interface{})
	if len(perf_insights_configuration_list) > 0 {
		perf_insights_configuration := perf_insights_configuration_list[0].(map[string]interface{})
		perf_insights_enabled = perf_insights_configuration["enabled"].(bool)
	}
	s := diff.Get("size").(string)

	if v, ok := nonsup[eng]; perf_insights_enabled && ok {
		if _, ok := v[s]; ok {
			return fmt.Errorf("RDS engine %s for instance size %s do not support Performance Insights.", engines[eng], s)
		}
	}
	st := ""
	if _, ok := diff.GetOk("storage_type"); ok {
		st = diff.Get("storage_type").(string)
		if st == "aurora-iopt1" {
			ev := diff.Get("engine_version").(string)
			if eng == 8 && compareEngineVersion(ev, "3.03.1") == -1 {
				return fmt.Errorf("RDS engine %s  do not support storage_type %s for version less than 3.03.1", engines[eng], st)
			}
			if eng == 9 && compareEngineVersion(ev, "13.10") == -1 {
				return fmt.Errorf("RDS engine %s  do not support storage_type %s for version less than 13.10", engines[eng], st)
			}
			if eng != 8 && eng != 9 {
				return fmt.Errorf("RDS engine %s  do not support storage_type %s ", engines[eng], st)
			}
		}
	}
	if v, ok := diff.GetOk("v2_scaling_configuration"); ok {
		cfgList := v.([]interface{})
		if len(cfgList) > 0 && s != "db.serverless" {
			return fmt.Errorf("Cannot set v2 scaling configuration for provisioned rds instance")
		}
		if len(cfgList) > 0 {
			cfg, ok := cfgList[0].(map[string]interface{})
			if !ok {
				return nil
			}
			minCap, ok := cfg["min_capacity"].(float64)
			if !ok {
				return nil
			}
			// seconds_until_auto_pause is Computed, so the planned value carries the
			// prior state value forward when the attribute is omitted from config
			// (it can't be unset by removing it). Only reject the min_capacity
			// conflict when the value is explicitly in the raw config; a
			// carried-forward value is dropped by expandV2ScalingConfiguration.
			// Presence is a null check only: a value that is set but not yet known
			// (e.g. from a variable) is still configured by the user.
			secondsConfigured := false
			if raw := diff.GetRawConfig(); !raw.IsNull() {
				if rawV2 := raw.GetAttr("v2_scaling_configuration"); !rawV2.IsNull() && rawV2.IsKnown() && rawV2.LengthInt() > 0 {
					if block := rawV2.AsValueSlice()[0]; block.IsKnown() {
						secondsConfigured = !block.GetAttr("seconds_until_auto_pause").IsNull()
					}
				}
			}
			// Keyed off presence alone: the schema restricts an explicit value to
			// 300-86400, and the planned value reads as 0 when it is not yet known.
			if secondsConfigured && minCap != 0 {
				return fmt.Errorf("seconds_until_auto_pause can only be set when min_capacity is 0 (auto-pause requires scaling to zero ACUs)")
			}
		}
	}
	if diff.Get("multi_az").(bool) && (eng == 8 || eng == 9 || eng == 16) {
		return fmt.Errorf("Cannot set multi_az for %s", engines[eng])

	}
	if diff.HasChange("storage_autoscaling") {
		if sas, ok := diff.GetOk("storage_autoscaling"); ok {
			for _, sa := range sas.([]interface{}) {
				m := sa.(map[string]interface{})
				enableAutoscaling := m["enable"].(bool)
				allocatedStorage := diff.Get("allocated_storage").(int)
				th := m["max_allocated_storage"].(int)

				if enableAutoscaling {
					// Validation for enabling autoscaling
					if st == "standard" || st == "aurora" || st == "aurora-iopt1" {
						return fmt.Errorf("storage_autoscaling is not supported for %s storage type", st)
					}
					as := allocatedStorage
					if as == 0 {
						as = 20
					}
					perDiff := (as - th) * 100 / as
					if perDiff > -10 {
						return fmt.Errorf("max_allocated_storage should be atleast 10%% of allocated_storage. Recommended is 26%%")
					}
				} else {
					if th != 0 {
						return fmt.Errorf("max_allocated_storage should be set to 0 when storage_autoscaling is being disabled")
					}
				}
			}
		}
	}
	if diff.HasChange("allocated_storage") {
		o, n := diff.GetChange("allocated_storage")
		oa := o.(int)
		na := n.(int)
		if oa > 0 {
			oa = na - (na * 10 / 100) // if original allocated storage is not set, assume it's 10% less than new allocated storage for validation purposes

			if na < oa {
				return fmt.Errorf("You can't reduce your allocated storage (%+v GiB) from what you originally configured for your source database instance (%+v GiB)", na, oa)
			}
			// Prevent division by zero when oa becomes 0 after recalculation
			if oa > 0 {
				perDiff := ((na - oa) * 100) / oa
				if perDiff < 10 {
					return fmt.Errorf("allocated_storage (%+v GiB) should be atleast 10%% of previous allocated_storage (%+v GiB)", na, oa)
				}
			}
		}
	}
	if eng == RDS_DOCUMENT_DB_ENGINE && diff.HasChange("enable_iam_auth") && diff.Get("enable_iam_auth").(bool) {
		return fmt.Errorf("enable_iam_auth is not supported for DocumentDB (engine 13)")
	}
	return nil
}

func enablePerformanceInstanceObject(pI map[string]interface{}) duplosdk.DuploRdsUpdatePerformanceInsights {
	obj := duplosdk.DuploRdsUpdatePerformanceInsights{}
	period := pI["retention_period"].(int)
	kmsid := pI["kms_key_id"].(string)
	enable := duplosdk.PerformanceInsightEnable{
		EnablePerformanceInsights:          pI["enabled"].(bool),
		PerformanceInsightsRetentionPeriod: period,
		PerformanceInsightsKMSKeyId:        kmsid,
		ApplyImmediately:                   true,
	}
	obj.Enable = &enable
	return obj
}

func performanceInsightsWaitUntilEnabled(ctx context.Context, c *duplosdk.Client, id string) error {
	stateConf := &retry.StateChangeConf{
		Pending:      []string{"false"},
		Target:       []string{"true"},
		MinTimeout:   10 * time.Second,
		PollInterval: 30 * time.Second,
		Timeout:      20 * time.Minute,
		Refresh: func() (interface{}, string, error) {
			status := "false"
			resp, err := c.RdsInstanceGet(id)
			if err != nil {
				return 0, "", err
			}
			if resp.EnablePerformanceInsights {
				status = "true"
			}
			return resp, status, nil
		},
	}
	log.Printf("[DEBUG] performanceInsightsWaitUntilAvailable (%s)", id)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}

func suppressIfPerformanceInsightsDisabled(k, old, new string, d *schema.ResourceData) bool {
	// Check if the `enable` field is set to false
	oldPI, newPI := d.GetChange("performance_insights.0.enabled")
	if !oldPI.(bool) && !newPI.(bool) { //both false return no change
		return true
	} else if oldPI.(bool) && newPI.(bool) { //both true check if kms and retention period has change
		if d.HasChange("performance_insights.0.kms_key_id") || d.HasChange("performance_insights.0.retention_period") {
			return false
		}
		return true
	}
	return false
}

func suppressKmsIfPerformanceInsightsDisabled(k, old, new string, d *schema.ResourceData) bool {
	oldPI, newPI := d.GetChange("performance_insights.0.enabled")
	if oldPI.(bool) && !newPI.(bool) {
		if d.HasChange("performance_insights.0.kms_key_id") {
			return true
		}
	}
	return false

}

func suppressRetentionPeriodIfPerformanceInsightsDisabled(k, old, new string, d *schema.ResourceData) bool {
	oldPI, newPI := d.GetChange("performance_insights.0.enabled")
	if oldPI.(bool) && !newPI.(bool) {
		if d.HasChange("performance_insights.0.retention_period") {
			return true
		}
	}
	return false

}

func rdsInstanceSyncParameterGroup(ctx context.Context, c *duplosdk.Client, id string, timeout time.Duration, paramName, paramType string) error {
	stateConf := &retry.StateChangeConf{
		Target:       []string{"updated"},
		Pending:      []string{"updating"},
		MinTimeout:   10 * time.Second,
		PollInterval: 50 * time.Second,
		Timeout:      timeout,
		Refresh: func() (interface{}, string, error) {
			status := "updating"
			resp, err := c.RdsInstanceGet(id)
			if err != nil {
				return 0, "", err
			}
			if paramType == "DBPARAM" && strings.Contains(resp.DBParameterGroupName, paramName) {
				status = "updated"
			}
			if paramType == "CLUSTERPARAM" && strings.Contains(resp.ClusterParameterGroupName, paramName) {
				status = "updated"
			}
			return resp, status, nil
		},
	}
	log.Printf("[DEBUG] RdsInstanceWaitUntilUnavailable (%s)", id)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}

// validateStoreDetailsInSecretManager validates, at plan time, a change to
// store_details_in_secret_manager on an existing instance so that a change which
// the backend cannot honour is rejected up front instead of silently succeeding
// and re-appearing on every apply.
//
// Two cases are rejected:
//  1. true -> false: the backend can move credentials into AWS Secrets Manager
//     but has no endpoint to move them back out, so the change never converges.
//  2. a change that must be persisted while no usable master password is
//     available: the flag is persisted only through the changePassword endpoint,
//     which requires a password. Without one the change cannot reach the backend.
//
// The validation runs only when the field is explicitly set in configuration, so
// an instance whose config omits the field (and whose backend value differs) is
// not newly rejected on provider upgrade.
func validateStoreDetailsInSecretManager(ctx context.Context, diff *schema.ResourceDiff, m interface{}) error {
	// Only applies to an existing resource; a brand-new instance has no id yet.
	if diff.Id() == "" {
		return nil
	}
	if !diff.HasChange("store_details_in_secret_manager") {
		return nil
	}

	// Skip when the field is not set in configuration: the diff is then only the
	// zero value against the backend state, not a change the user asked for.
	raw := diff.GetRawConfig()
	if raw.IsNull() {
		return nil
	}
	if attr := raw.GetAttr("store_details_in_secret_manager"); attr.IsNull() {
		return nil
	}

	old, new := diff.GetChange("store_details_in_secret_manager")
	if old.(bool) && !new.(bool) {
		return fmt.Errorf("store_details_in_secret_manager cannot be changed from true to false: " +
			"DuploCloud can store the RDS credentials in AWS Secrets Manager but cannot remove them once stored. " +
			"Keep store_details_in_secret_manager = true, or destroy and recreate the instance without it")
	}

	// Persisting the flag requires a usable master password. Mirror the apply-time
	// guard: a password is unusable when it is unset, or when it is the placeholder
	// supplied for a snapshot restore.
	if !masterPasswordIsUsable(diff.Get("master_password").(string), diff.Get("snapshot_id").(string)) {
		return fmt.Errorf("store_details_in_secret_manager requires a master_password. " +
			"Set master_password to the database's master password so DuploCloud can store the credentials in AWS Secrets Manager. " +
			"For a snapshot-restored instance, use the original source database's password")
	}
	return nil
}

// masterPasswordIsUsable reports whether a master password can drive the
// changePassword endpoint. It is unusable when unset, or when it is the
// placeholder value supplied for a snapshot restore (the real credentials then
// come from the snapshot, so applying the placeholder would be wrong).
func masterPasswordIsUsable(masterPassword, snapshotID string) bool {
	return masterPassword != "" && !(snapshotID != "" && masterPassword == "donotuse")
}

func validateRDSGroupParameters(ctx context.Context, diff *schema.ResourceDiff, m interface{}) error {
	engines := map[int]string{
		0:  "MySQL",
		1:  "PostgreSQL",
		2:  "MsftSQL-Express",
		3:  "MsftSQL-Standard",
		8:  "Aurora-MySQL",
		9:  "Aurora-PostgreSQL",
		10: "MsftSQL-Web",
		11: "Aurora-Serverless-MySql",
		12: "Aurora-Serverless-PostgreSql",
		13: "DocumentDB",
		14: "MariaDB",
		16: "Aurora",
	}

	eng := diff.Get("engine").(int)
	if isOnlyClusterGroupParameterSupportDb(eng) && diff.Get("parameter_group_name").(string) != "" {
		return fmt.Errorf("RDS engine %s  do not support  parameter_group_name ", engines[eng])
	} else if !isClusterGroupParameterSupportDb(eng) && diff.Get("cluster_parameter_group_name").(string) != "" && eng != 13 {
		return fmt.Errorf("RDS engine %s  do not support  cluster_parameter_group_name ", engines[eng])
	}
	return nil
}

func rdsInstanceSyncMonitoringInterval(ctx context.Context, c *duplosdk.Client, id string, timeout time.Duration, monitoringInterval int) error {
	stateConf := &retry.StateChangeConf{
		Target:       []string{"updated"},
		Pending:      []string{"updating"},
		MinTimeout:   10 * time.Second,
		PollInterval: 50 * time.Second,
		Timeout:      timeout,
		Refresh: func() (interface{}, string, error) {
			status := "updating"
			resp, err := c.RdsInstanceGet(id)
			if err != nil {
				return 0, "", err
			}
			if monitoringInterval == resp.MonitoringInterval && resp.InstanceStatus == "available" {
				status = "updated"
			}

			return resp, status, nil
		},
	}
	log.Printf("[DEBUG] rdsInstanceSyncMonitoringInterval (%s)", id)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}

func diffSuppressDefaultParameterName(k, old, new string, d *schema.ResourceData) bool {
	// If both values are identical, suppress the diff
	if old == new {
		return true
	}

	// Define the known default prefix (assuming "default" is a prefix)
	defaultPrefix := "default."

	// Check if the field was not explicitly set in Terraform
	if !d.HasChange(k) {
		// If the API returns a default value, suppress the diff
		if strings.Contains(new, "") && strings.Contains(old, defaultPrefix) {
			return true
		}
	}

	// If both old and new values contain the default prefix, suppress the diff
	if strings.Contains(old, defaultPrefix) && strings.Contains(new, defaultPrefix) {
		return true
	}

	// If transitioning from a default value to a custom value, allow diff
	// If transitioning from a custom value back to a default value, allow diff
	if (strings.Contains(old, defaultPrefix) && !strings.Contains(new, defaultPrefix)) ||
		(!strings.Contains(old, defaultPrefix) && strings.Contains(new, defaultPrefix)) {
		return false
	}

	return false
}
