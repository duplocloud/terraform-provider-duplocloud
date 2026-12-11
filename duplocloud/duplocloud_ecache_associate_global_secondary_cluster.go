package duplocloud

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/duplocloud/terraform-provider-duplocloud/duplosdk"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func ecacheReplicationGroupSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"tenant_id": {
			Description:  "The GUID of the tenant that the elasticache instance datastore has been created in.",
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validation.IsUUID,
		},
		"global_datastore_id": {
			Description: "Specify the global datastore name with which the secondary regional cluster should be associated.",
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
		},
		"description": {
			Description:      "The description for secondary cluster",
			Type:             schema.TypeString,
			Computed:         true,
			Optional:         true,
			DiffSuppressFunc: diffSuppressWhenNotCreating,
		},
		"secondary_tenant_id": {
			Description:  "The tenant_id where secondary cluster need to be created. **NOTE** The tenant_id must belong to a region different from that of the primary cluster.",
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validation.IsUUID,
		},
		"secondary_cluster_name": {
			Description: "The name of the elasticache instance that need to be created as secondary regional cluster.",
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
		},
		"identifier": {
			Description: "Fullname for secondary regional cluster",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"secondary_region": {
			Description: "Region of secondary cluster",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"secondary_kms_key": {
			Description: "Specify kms key for secondary cluster",
			Type:        schema.TypeString,
			Optional:    true,
			ForceNew:    true,
		},
		"auth_token": {
			Description: "Set a password for authenticating to the ElastiCache instance.\n\n" +
				"See AWS documentation for the [required format](https://docs.aws.amazon.com/AmazonElastiCache/latest/red-ug/auth.html) of this field.",
			Type:      schema.TypeString,
			Sensitive: true,
			Optional:  true,
			ForceNew:  true,
			ValidateFunc: validation.All(
				validation.StringLenBetween(16, 128),
				validation.StringMatch(regexp.MustCompile(`^[a-zA-Z0-9!&#$<>^-]*$`), "Invalid AWS Elasticache Redis password"),
			),
		},
		// Snapshot settings for the secondary cluster. The global-datastore member Get does not
		// surface any of these three, so they are write-mostly: set on create, modifiable via the
		// ModifyReplicationGroup passthrough, and intentionally NOT read back (Read leaves them as
		// the last-applied config value, which keeps them from perpetually drifting). They are
		// Optional+Computed (mirroring duplocloud_ecache_instance) so that dropping one from config
		// retains the existing setting instead of sending a zero value that would disable it.
		"snapshot_retention_limit": {
			Description:  "Specify retention limit in days for the secondary cluster. Accepted values - 1-35.",
			Type:         schema.TypeInt,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.IntBetween(1, 35),
		},
		"snapshot_window": {
			Description:      "Specify snapshot window for the secondary cluster. The daily time range (in UTC) during which ElastiCache begins taking a daily snapshot of your node group (shard). Example: 05:00-09:00. If you do not specify this parameter, ElastiCache automatically chooses an appropriate time range.",
			Type:             schema.TypeString,
			Optional:         true,
			Computed:         true,
			ValidateDiagFunc: isValidSnapshotWindow(),
		},
		"preferred_maintenance_window": {
			Description:      "Specify the weekly time range (in UTC) during which system maintenance can occur for the secondary cluster. Example: sun:23:00-mon:01:30.",
			Type:             schema.TypeString,
			Optional:         true,
			Computed:         true,
			ValidateDiagFunc: isValidPreferredMaintenanceWindow(),
		},
	}
}

// isValidPreferredMaintenanceWindow validates a weekly maintenance window of the form
// "ddd:hh24:mi-ddd:hh24:mi" (UTC). AWS ElastiCache requires the window to span at least
// 60 minutes, so - like isValidSnapshotWindow does for snapshot_window - this rejects any
// window shorter than one hour, accounting for windows that wrap across day boundaries
// (e.g. sun:23:00-mon:01:30).
func isValidPreferredMaintenanceWindow() schema.SchemaValidateDiagFunc {
	format := regexp.MustCompile(`^(mon|tue|wed|thu|fri|sat|sun):([01]\d|2[0-3]):[0-5]\d-(mon|tue|wed|thu|fri|sat|sun):([01]\d|2[0-3]):[0-5]\d$`)
	days := map[string]int{"mon": 0, "tue": 1, "wed": 2, "thu": 3, "fri": 4, "sat": 5, "sun": 6}

	// minuteOfWeek converts a "ddd:hh24:mi" point to its absolute minute within the week.
	// The regex has already validated that the hour and minute fields are numeric.
	minuteOfWeek := func(point string) int {
		parts := strings.Split(point, ":")
		hh, _ := strconv.Atoi(parts[1])
		mi, _ := strconv.Atoi(parts[2])
		return days[parts[0]]*24*60 + hh*60 + mi
	}

	return func(i interface{}, path cty.Path) diag.Diagnostics {
		if i == nil {
			return nil
		}

		var diags diag.Diagnostics
		v, ok := i.(string)
		if !ok {
			return append(diags, diag.Diagnostic{
				Severity: diag.Error,
				Summary:  "Invalid input type for 'preferred_maintenance_window'. Expected a string.",
				Detail:   "The 'preferred_maintenance_window' value must be a string formatted as 'ddd:hh24:mi-ddd:hh24:mi'.",
			})
		}

		if v == "" {
			return nil
		}

		if !format.MatchString(v) {
			return append(diags, diag.Diagnostic{
				Severity: diag.Error,
				Summary:  "Invalid 'preferred_maintenance_window' format.",
				Detail:   fmt.Sprintf("The value '%s' must be in the format 'ddd:hh24:mi-ddd:hh24:mi' (UTC), e.g. 'sun:23:00-mon:01:30'.", v),
			})
		}

		endpoints := strings.SplitN(v, "-", 2)
		duration := minuteOfWeek(endpoints[1]) - minuteOfWeek(endpoints[0])
		if duration < 0 {
			// Window wraps across the week boundary (e.g. sun:23:00-mon:01:30).
			// A zero-length window (duration == 0) is left as-is so it fails the
			// 60-minute check below rather than being read as a full 7-day window.
			duration += 7 * 24 * 60
		}

		if duration < 60 {
			return append(diags, diag.Diagnostic{
				Severity: diag.Error,
				Summary:  "Insufficient time window in 'preferred_maintenance_window'.",
				Detail:   fmt.Sprintf("The window between the start ('%s') and end ('%s') must be at least 60 minutes. For example, 'sun:23:00-mon:00:00' is valid, but 'sun:23:00-sun:23:30' is not.", endpoints[0], endpoints[1]),
			})
		}

		return nil
	}
}

// SCHEMA for resource crud
func resourceDuploEcacheReplicationGroup() *schema.Resource {
	return &schema.Resource{
		Description: "`duplocloud_ecache_associate_global_secondary_cluster` used to associate Amazon ElastiCache  secondary regional cluster to global datastore's" +
			"<p>This resource currently supports, define and manage only Redis based regional cluster" +
			"</p>",

		ReadContext:   resourceDuploEcacheReplicationGroupRead,
		CreateContext: resourceDuploEcacheReplicationGroupCreate,
		UpdateContext: resourceDuploEcacheReplicationGroupUpdate,
		DeleteContext: resourceDuploEcacheReplicationGroupDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(40 * time.Minute),
			Update: schema.DefaultTimeout(40 * time.Minute),
			Delete: schema.DefaultTimeout(15 * time.Minute),
		},
		Schema: ecacheReplicationGroupSchema(),
	}
}

// CREATE resource
func resourceDuploEcacheReplicationGroupCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {

	tenantID := d.Get("tenant_id").(string)
	rq := duplosdk.DuploEcacheReplicationGroup{
		Description:              d.Get("description").(string),
		SecondaryTenantId:        d.Get("secondary_tenant_id").(string),
		GlobalReplicationGroupId: d.Get("global_datastore_id").(string),
		ReplicationGroupId:       d.Get("secondary_cluster_name").(string),
		KmsKeyId:                 d.Get("secondary_kms_key").(string),
		AuthToken:                d.Get("auth_token").(string),
	}
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupCreate(%s): start", tenantID)

	c := m.(*duplosdk.Client)

	// A global datastore secondary must mirror the primary's Multi-AZ setting (the UI does
	// this too). The associate resource does not take multi_az_enabled from the user, so
	// inherit it from the primary member of the global datastore at create time instead of
	// letting the backend default it to false.
	if multiAZ, ok := inheritPrimaryMultiAZ(c, tenantID, rq.GlobalReplicationGroupId); ok {
		rq.MultiAZEnabled = &multiAZ
	}

	rp, cerr := c.DuploEcacheReplicationGroupCreate(tenantID, &rq)
	if cerr != nil {
		return diag.Errorf("DuploEcacheReplicationGroupCreate failed to create global datastore : %s", cerr)
	}
	id := fmt.Sprintf("%s/ecacheReplicationGroup/%s/%s/%s", tenantID, rq.SecondaryTenantId, rq.GlobalReplicationGroupId, rq.ReplicationGroupId)
	err := replicationGroupWaitUntilAvailable(ctx, c, tenantID, rq.GlobalReplicationGroupId, rq.SecondaryTenantId, rp.ReplicationGroupId, d.Timeout("create"))
	if err != nil {
		return diag.Errorf("Error waiting for ECache secondary cluster '%s' to become ready: %s", rq.ReplicationGroupId, err)
	}
	d.SetId(id)

	// Apply any snapshot settings on the freshly associated secondary. These are not accepted by
	// the associate API, so push them through the ModifyReplicationGroup passthrough once the
	// secondary is available.
	if diags := applyEcacheSecondarySnapshotSettings(ctx, c, d, false); diags != nil {
		return diags
	}

	diags := resourceDuploEcacheReplicationGroupRead(ctx, d, m)
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupCreate(%s, %s): end", tenantID, rp.GlobalReplicationGroup.GlobalReplicationGroupId)
	return diags
}

// UPDATE resource
//
// The only mutable attributes on the secondary are its snapshot settings; everything else is
// ForceNew. All three are routed through the ModifyReplicationGroup passthrough.
func resourceDuploEcacheReplicationGroupUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tenantID := d.Get("tenant_id").(string)
	name := d.Get("secondary_cluster_name").(string)
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupUpdate(%s, %s): start", tenantID, name)

	c := m.(*duplosdk.Client)
	// These fields are write-mostly (Read never refreshes them). On SDKv2, an UpdateContext that
	// returns an error still persists the planned new values to state, so a failed modify would
	// leave state showing the un-applied values, the next plan would look clean, and the change
	// would never retry. Partial mode makes the early error return persist the prior state instead,
	// keeping the diff alive until the update actually succeeds.
	d.Partial(true)
	if diags := applyEcacheSecondarySnapshotSettings(ctx, c, d, true); diags != nil {
		return diags
	}
	d.Partial(false)

	diags := resourceDuploEcacheReplicationGroupRead(ctx, d, m)
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupUpdate(%s, %s): end", tenantID, name)
	return diags
}

// applyEcacheSecondarySnapshotSettings pushes the secondary cluster's snapshot settings
// (snapshot_retention_limit, snapshot_window, preferred_maintenance_window) through the AWS
// ModifyReplicationGroup passthrough (POST v3/subscriptions/{id}/aws/ecache/modify), keyed on the
// secondary's replication-group id ("duplo-"+secondary_cluster_name). The associate API does not
// accept these fields and the global-datastore member Get does not return them, so they are
// write-mostly: applied here on create and re-applied on update. When onUpdate is true only changed
// fields are sent; on create every configured (non-empty) field is sent. The modify runs against
// the secondary's own tenant/subscription. Returns nil when there is nothing to push.
func applyEcacheSecondarySnapshotSettings(ctx context.Context, c *duplosdk.Client, d *schema.ResourceData, onUpdate bool) diag.Diagnostics {
	secTenantID := d.Get("secondary_tenant_id").(string)
	name := d.Get("secondary_cluster_name").(string)

	rq := &duplosdk.DuploEcacheModifyRequest{
		ReplicationGroupId: "duplo-" + name,
		ApplyImmediately:   true,
	}
	changed := false

	if (onUpdate && d.HasChange("snapshot_retention_limit")) || (!onUpdate && d.Get("snapshot_retention_limit").(int) > 0) {
		v := d.Get("snapshot_retention_limit").(int)
		rq.SnapshotRetentionLimit = &v
		changed = true
	}
	if (onUpdate && d.HasChange("snapshot_window")) || (!onUpdate && d.Get("snapshot_window").(string) != "") {
		v := d.Get("snapshot_window").(string)
		rq.SnapshotWindow = &v
		changed = true
	}
	if (onUpdate && d.HasChange("preferred_maintenance_window")) || (!onUpdate && d.Get("preferred_maintenance_window").(string) != "") {
		v := d.Get("preferred_maintenance_window").(string)
		rq.PreferredMaintenanceWindow = &v
		changed = true
	}

	if !changed {
		return nil
	}

	log.Printf("[DEBUG] applyEcacheSecondarySnapshotSettings(%s, %s): applying snapshot settings (onUpdate=%t)", secTenantID, name, onUpdate)
	if cerr := c.EcacheInstanceModify(secTenantID, rq); cerr != nil {
		return diag.Errorf("Error updating snapshot settings for ECache secondary cluster '%s': %s", name, cerr)
	}

	// The modify is asynchronous and transitions the instance out of "available"; wait for it to
	// settle so a subsequent Read reflects a stable cluster.
	_ = ecacheInstanceWaitUntilUnavailable(ctx, c, secTenantID, name, 150*time.Second)
	if err := ecacheInstanceWaitUntilAvailable(ctx, c, secTenantID, name); err != nil {
		return diag.Errorf("Error waiting for ECache secondary cluster '%s' to be available after snapshot settings update: %s", name, err)
	}
	return nil
}

// inheritPrimaryMultiAZ resolves the primary member of the given global datastore and
// returns its multi_az_enabled setting, so a newly associated secondary can mirror it.
// It returns ok=false (and logs) when the value cannot be determined, in which case the
// caller leaves the request's default unchanged rather than failing the create.
func inheritPrimaryMultiAZ(c *duplosdk.Client, tenantID, globalDatastoreID string) (bool, bool) {
	gds, err := c.DuploEcacheGlobalDatastoreGet(tenantID, globalDatastoreID)
	if err != nil || gds == nil {
		log.Printf("[WARN] ecache secondary: could not fetch global datastore %s to inherit multi_az_enabled: %v", globalDatastoreID, err)
		return false, false
	}
	for _, mem := range gds.Members {
		if !strings.EqualFold(mem.Role, "primary") {
			continue
		}
		primaryTenant := mem.TenantId
		if primaryTenant == "" {
			primaryTenant = tenantID
		}
		// EcacheInstanceGet re-adds the "duplo-" prefix, so strip it from the member id.
		primaryName := strings.TrimPrefix(mem.ReplicationGroupId, "duplo-")
		primary, perr := c.EcacheInstanceGet(primaryTenant, primaryName)
		if perr != nil || primary == nil {
			log.Printf("[WARN] ecache secondary: could not fetch primary instance %s to inherit multi_az_enabled: %v", primaryName, perr)
			return false, false
		}
		return primary.MultiAZEnabled, true
	}
	log.Printf("[WARN] ecache secondary: no primary member found in global datastore %s; multi_az_enabled not inherited", globalDatastoreID)
	return false, false
}

func replicationGroupWaitUntilAvailable(ctx context.Context, c *duplosdk.Client, tenantID, gDatastore, secTenantId, name string, d time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Pending:      []string{"pending"},
		Target:       []string{"ready"},
		MinTimeout:   10 * time.Second,
		PollInterval: 30 * time.Second,
		Timeout:      d,
		Refresh: func() (interface{}, string, error) {
			resp, m, err := c.DuploEcacheReplicationGroupGet(tenantID, gDatastore, secTenantId, name)
			status := "pending"
			if resp != nil && resp.Status == "available" && m.Status == "associated" {
				status = "ready"
			}

			return resp, status, err
		},
	}
	log.Printf("[DEBUG] replicationGroupWaitUntilAvailable (%s, %s)", tenantID, name)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}

func resourceDuploEcacheReplicationGroupRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {

	// Parse the identifying attributes
	id := d.Id()
	idParts := strings.Split(id, "/")
	if len(idParts) != 5 {
		return diag.Errorf("invalid resource id")
	}
	tenantID, secTenantId, globalDatastore, name := idParts[0], idParts[2], idParts[3], idParts[4]
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupRead(%s,%s,%s, %s): start", tenantID, secTenantId, globalDatastore, name)

	// Get the object from Duplo, detecting a missing object
	fullName := "duplo-" + name
	c := m.(*duplosdk.Client)
	duplo, member, err := c.DuploEcacheReplicationGroupGet(tenantID, globalDatastore, secTenantId, fullName)
	if err != nil {
		if err.Status() == 404 {
			log.Printf("Unable to fetch Ecache Replication Group")
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}
	if duplo == nil {
		d.SetId("")
		return nil
	}

	// Convert the object into Terraform resource data
	d.Set("tenant_id", tenantID)
	d.Set("description", duplo.GlobalReplicationGroupDescription)
	d.Set("secondary_cluster_name", name)
	d.Set("global_datastore_id", duplo.GlobalReplicationGroupId)
	d.Set("identifier", fullName)
	d.Set("secondary_region", member.ReplicationGroupRegion)
	d.Set("secondary_tenant_id", secTenantId)
	d.Set("secondary_kms_key", member.KmsKeyId)
	d.Set("auth_token", member.AuthToken)
	// snapshot_retention_limit, snapshot_window and preferred_maintenance_window are deliberately
	// NOT set here: the global-datastore member Get does not surface them. Leaving them untouched
	// keeps the last-applied config value in state (write-mostly), which avoids perpetual drift
	// while still letting HasChange drive the Update path.
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupRead(%s, %s): end", tenantID, name)
	return nil
}

func resourceDuploEcacheReplicationGroupDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	id := d.Id()
	idParts := strings.Split(id, "/")
	if len(idParts) != 5 {
		return diag.Errorf("invalid resource id %s", id)
	}
	tenantID, secTenantId, globalDatastore, name := idParts[0], idParts[2], idParts[3], idParts[4]
	fullName := "duplo-" + name
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupDelete(%s, %s): start", tenantID, name)

	c := m.(*duplosdk.Client)
	err := globalDatastoreWaitUntilAvailable(ctx, c, tenantID, globalDatastore, d.Timeout("delete"))
	if err != nil {
		return diag.Errorf("globalDatastoreWaitUntilAvailable Waiting for global datastore to be available failed %s", err)

	}

	cerr := c.DuploEcacheReplicationGroupDisassociate(tenantID, d.Get("secondary_region").(string), globalDatastore, fullName)
	if cerr != nil {
		if cerr.Status() == 404 {
			log.Printf("Unable to disassociate Replication group from Datastore %s", cerr.Error())
			return nil
		}
		return diag.FromErr(cerr)
	}
	time.Sleep(2 * time.Minute)
	err = replicationGroupWaitUntilUnAvailable(ctx, c, tenantID, globalDatastore, secTenantId, fullName, d.Timeout("delete"))
	if err != nil {
		return diag.Errorf("Unable to delete secondary redis cluster after disassociation %s", cerr)

	}
	log.Printf("[TRACE] Secondary cluster %s disassociated \n Started cluster cleanup", fullName)

	// After disassociation, the backend clears the secondary instance's
	// GlobalReplicationGroupId asynchronously once AWS finishes detaching. The member can
	// disappear from the global datastore's member list (what the wait above polls) before
	// the stored instance is updated, and the delete guard rejects with a 400
	// ("...associated with Global Datastore") until it clears. Retry the delete until the
	// association clears (or the configured delete timeout expires) instead of failing on
	// the first attempt.
	delErr := retry.RetryContext(ctx, d.Timeout("delete"), func() *retry.RetryError {
		cerr := c.EcacheInstanceDelete(secTenantId, name)
		if cerr != nil {
			if cerr.Status() == 404 {
				return nil // already gone
			}
			if cerr.Status() == 400 && strings.Contains(cerr.Error(), "associated with Global Datastore") {
				return retry.RetryableError(cerr)
			}
			return retry.NonRetryableError(cerr)
		}
		return nil
	})
	if delErr != nil {
		return diag.FromErr(delErr)
	}

	// Wait up to 60 seconds for Duplo to show the object as deleted.
	diag := waitForResourceToBeMissingAfterDelete(ctx, d, "Secondary ecache instance", id, func() (interface{}, duplosdk.ClientError) {
		return c.EcacheInstanceGet(secTenantId, name)
	})

	// Wait for some time to deal with consistency issues.
	if diag == nil {
		time.Sleep(time.Duration(90) * time.Second)
	}
	log.Printf("[TRACE] resourceDuploEcacheReplicationGroupDelete(%s, %s): end", tenantID, name)

	return nil
}

func replicationGroupWaitUntilUnAvailable(ctx context.Context, c *duplosdk.Client, tenantID, gDatastore, secTenantId, name string, d time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Pending:      []string{"pending"},
		Target:       []string{"ready"},
		MinTimeout:   10 * time.Second,
		PollInterval: 30 * time.Second,
		Timeout:      d,
		Refresh: func() (interface{}, string, error) {
			_, resp, err := c.DuploEcacheReplicationGroupGet(tenantID, gDatastore, secTenantId, name)
			status := "pending"
			if resp == nil {
				status = "ready"
			}

			return resp, status, err
		},
	}
	log.Printf("[DEBUG] replicationGroupWaitUntilAvailable (%s, %s)", tenantID, name)
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}
