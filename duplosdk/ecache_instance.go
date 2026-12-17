package duplosdk

import (
	"fmt"
	"log"
)

// DuploEcacheInstance is a Duplo SDK object that represents an ECache instance
type DuploEcacheInstance struct {
	// NOTE: The TenantID field does not come from the backend - we synthesize it
	TenantID string `json:"-"`

	// NOTE: The Name field does not come from the backend - we synthesize it
	Name string `json:"Name"`

	Identifier                        string   `json:"Identifier"`
	Arn                               string   `json:"Arn"`
	Endpoint                          string   `json:"Endpoint,omitempty"`
	ConfigurationEndpoint             string   `json:"ConfigurationEndpoint,omitempty"`
	CacheType                         int      `json:"CacheType,omitempty"`
	EngineVersion                     string   `json:"EngineVersion,omitempty"`
	Size                              string   `json:"Size,omitempty"`
	Replicas                          int      `json:"Replicas,omitempty"`
	EncryptionAtRest                  bool     `json:"EnableEncryptionAtRest,omitempty"`
	EncryptionInTransit               bool     `json:"EnableEncryptionAtTransit,omitempty"`
	KMSKeyID                          string   `json:"KmsKeyId,omitempty"`
	AuthToken                         string   `json:"AuthToken,omitempty"`
	ParameterGroupName                string   `json:"ParameterGroupName,omitempty"`
	InstanceStatus                    string   `json:"InstanceStatus,omitempty"`
	EnableClusterMode                 bool     `json:"ClusteringEnabled,omitempty"`
	AutomaticFailoverEnabled          bool     `json:"AutomaticFailoverEnabled,omitempty"`
	MultiAZEnabled                    bool     `json:"MultiAZEnabled,omitempty"`
	NumberOfShards                    int      `json:"NoOfShards,omitempty"`
	SnapshotName                      string   `json:"SnapshotName,omitempty"`
	SnapshotArns                      []string `json:"SnapshotArns,omitempty"`
	SnapshotRetentionLimit            int      `json:"SnapshotRetentionLimit,omitempty"`
	SnapshotWindow                    string   `json:"SnapshotWindow,omitempty"`
	IsGlobal                          bool     `json:"IsGlobal"`
	SecondaryTenantId                 string   `json:"SecondaryTenantId,omitempty"`
	GlobalReplicationGroupDescription string   `json:"GlobalReplicationGroupDescription,omitempty"`
	GlobalReplicationGroupId          string   `json:"GlobalReplicationGroupId,omitempty"`
	IsPrimary                         bool     `json:"IsPrimary,omitempty"`

	LogDeliveryConfigurations []LogDeliveryConfigurationResponse `json:"LogDeliveryConfigurations,omitempty"`
}

// LogDeliveryConfigurationResponse represents a log delivery config as returned by the API.
// Field values are wrapped in {"Value": "..."} objects.
type LogDeliveryConfigurationResponse struct {
	DestinationDetails *DestinationDetails      `json:"DestinationDetails,omitempty"`
	DestinationType    *LogDeliveryValueWrapper `json:"DestinationType,omitempty"`
	LogFormat          *LogDeliveryValueWrapper `json:"LogFormat,omitempty"`
	LogType            *LogDeliveryValueWrapper `json:"LogType,omitempty"`
	Status             *LogDeliveryValueWrapper `json:"Status,omitempty"`
}

type LogDeliveryValueWrapper struct {
	Value string `json:"Value"`
}

type AddDuploEcacheInstanceRequest struct {
	DuploEcacheInstance                                          // Embedded struct
	LogDeliveryConfigurations *[]LogDeliveryConfigurationRequest `json:"LogDeliveryConfigurations,omitempty"`
}

// Modeled after the class of the same name in 'RDSConfiguration.cs
// Represents an item in the response array from v2/subscriptions/{tenantID}/ECacheDBInstance
type DuploEcacheInstanceDetails struct {
	TenantID string `json:"TenantId"`

	Identifier                string `json:"Identifier"`
	Arn                       string `json:"Arn"`
	Endpoint                  string `json:"Endpoint"`
	CacheType                 int64  `json:"CacheType"`
	EngineVersion             string `json:"EngineVersion"`
	Size                      string `json:"Size"`
	Replicas                  int64  `json:"Replicas"`
	EnableEncryptionAtREST    bool   `json:"EnableEncryptionAtRest"`
	EnableEncryptionAtTransit bool   `json:"EnableEncryptionAtTransit"`

	InstanceStatus string `json:"InstanceStatus"`

	ClusteringEnabled bool  `json:"ClusteringEnabled"`
	NoOfShards        int64 `json:"NoOfShards"`

	Version                string        `json:"Version"`
	ClusterIdentifier      string        `json:"ClusterIdentifier"`
	SnapshotArns           []interface{} `json:"SnapshotArns"`
	SnapshotRetentionLimit int64         `json:"SnapshotRetentionLimit"`
}

type LogDeliveryConfigurationRequest struct {
	DestinationType    string              `json:"DestinationType,omitempty"`
	LogFormat          string              `json:"LogFormat,omitempty"`
	LogType            string              `json:"LogType,omitempty"`
	DestinationDetails *DestinationDetails `json:"DestinationDetails,omitempty"`
}

type DestinationDetails struct {
	CloudWatchLogsDetails  *CloudWatchLogsDestinationDetails `json:"CloudWatchLogsDetails,omitempty"`
	KinesisFirehoseDetails *KinesisFirehoseDetails           `json:"KinesisFirehoseDetails,omitempty"`
}

type CloudWatchLogsDestinationDetails struct {
	LogGroup string `json:"LogGroup,omitempty"`
}

type KinesisFirehoseDetails struct {
	DeliveryStream string `json:"DeliveryStream,omitempty"`
}

/*************************************************
 * API CALLS to duplo
 */

// EcacheInstanceCreate creates an ECache instance via the Duplo API.
func (c *Client) EcacheInstanceCreate(tenantID string, duploObject *AddDuploEcacheInstanceRequest) (*DuploEcacheInstance, ClientError) {
	return c.EcacheInstanceCreateOrUpdate(tenantID, duploObject, false)
}

// EcacheInstanceUpdate updates an ECache instance via the Duplo API.
func (c *Client) EcacheInstanceUpdate(tenantID string, duploObject *AddDuploEcacheInstanceRequest) (*DuploEcacheInstance, ClientError) {
	return c.EcacheInstanceCreateOrUpdate(tenantID, duploObject, true)
}

// EcacheInstanceCreateOrUpdate creates or updates an ECache instance via the Duplo API.
func (c *Client) EcacheInstanceCreateOrUpdate(tenantID string, duploObject *AddDuploEcacheInstanceRequest, updating bool) (*DuploEcacheInstance, ClientError) {

	// Build the request
	verb := "POST"
	if updating {
		verb = "PUT"
	}

	// Call the API.
	var rp DuploEcacheInstance
	err := c.doAPIWithRequestBody(
		verb,
		fmt.Sprintf("ECacheInstanceUpdate(%s, duplo-%s)", tenantID, duploObject.Name),
		fmt.Sprintf("subscriptions/%s/ECacheInstanceUpdate", tenantID),
		&duploObject,
		&rp,
	)

	return &rp, err
}

// EcacheInstanceDelete deletes an ECache instance via the Duplo API.
func (c *Client) EcacheInstanceDelete(tenantID, name string) ClientError {
	return c.deleteAPI(
		fmt.Sprintf("EcacheInstanceDelete(%s, duplo-%s)", tenantID, name),
		fmt.Sprintf("v2/subscriptions/%s/ECacheDBInstance/duplo-%s", tenantID, name),
		nil)
}

type DuplocloudEcacheSnapshotRetentionLimitUpdateRequest struct {
	Identifier             string `json:"Identifier"`
	SnapshotRetentionLimit string `json:"SnapshotRetentionLimit"`
}

func (c *Client) EcacheInstanceUpdateSnapshotRetentionLimit(tenantID, name string, rq DuplocloudEcacheSnapshotRetentionLimitUpdateRequest) ClientError {
	return c.postAPI(
		fmt.Sprintf("EcacheInstanceUpdateSnapshotRetentionLimit(%s, duplo-%s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/ECacheInstanceUpdateRetentionLimit", tenantID),
		&rq, nil)
}

type DuplocloudEcacheAutomaticFailoverUpdateRequest struct {
	Identifier               string `json:"Identifier"`
	AutomaticFailoverEnabled bool   `json:"AutomaticFailoverEnabled"`
}

func (c *Client) EcacheInstanceUpdateAutomaticFailover(tenantID, name string, rq DuplocloudEcacheAutomaticFailoverUpdateRequest) ClientError {
	return c.postAPI(
		fmt.Sprintf("EcacheInstanceUpdateAutomaticFailover(%s, duplo-%s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/ECacheInstanceUpdateAutomaticFailover", tenantID),
		&rq, nil)
}

type DuplocloudEcacheMultiAZUpdateRequest struct {
	Identifier     string `json:"Identifier"`
	MultiAZEnabled bool   `json:"MultiAZEnabled"`
}

func (c *Client) EcacheInstanceUpdateMultiAZ(tenantID, name string, rq DuplocloudEcacheMultiAZUpdateRequest) ClientError {
	return c.postAPI(
		fmt.Sprintf("EcacheInstanceUpdateMultiAZ(%s, duplo-%s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/ECacheInstanceUpdateMultiAZ", tenantID),
		&rq, nil)
}

type DuplocloudEcacheReplicasUpdateRequest struct {
	Identifier string `json:"Identifier"`
	Replicas   int    `json:"Replicas"`
}

func (c *Client) EcacheInstanceUpdateReplicas(tenantID, name string, rq DuplocloudEcacheReplicasUpdateRequest) ClientError {
	return c.postAPI(
		fmt.Sprintf("EcacheInstanceUpdateReplicas(%s, duplo-%s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/ECacheInstanceUpdateReplicas", tenantID),
		&rq, nil)
}

// DuploEcacheModifyRequest is a passthrough to AWS ModifyReplicationGroup.
// Use pointer fields so that only the fields you set are included in the JSON payload.
type DuploEcacheModifyRequest struct {
	ReplicationGroupId         string  `json:"ReplicationGroupId"`
	ApplyImmediately           bool    `json:"ApplyImmediately"`
	AutomaticFailoverEnabled   *bool   `json:"AutomaticFailoverEnabled,omitempty"`
	MultiAZEnabled             *bool   `json:"MultiAZEnabled,omitempty"`
	SnapshotRetentionLimit     *int    `json:"SnapshotRetentionLimit,omitempty"`
	SnapshotWindow             *string `json:"SnapshotWindow,omitempty"`
	PreferredMaintenanceWindow *string `json:"PreferredMaintenanceWindow,omitempty"`
	CacheNodeType              *string `json:"CacheNodeType,omitempty"`
	CacheParameterGroupName    *string `json:"CacheParameterGroupName,omitempty"`
	EngineVersion              *string `json:"EngineVersion,omitempty"`
}

// EcacheInstanceModify calls the v3 passthrough endpoint that maps to AWS ModifyReplicationGroup.
// Uses retry with backoff because the cluster or its nodes may still be transitioning
// (e.g., after a replica count change) and AWS returns 400 until all nodes are available.
func (c *Client) EcacheInstanceModify(tenantID string, rq *DuploEcacheModifyRequest) ClientError {
	// The endpoint returns the full AWS ModifyReplicationGroup response.
	// Use a map to absorb it — we don't need the response contents.
	var rp map[string]interface{}
	conf := NewRetryConf()
	return c.postAPIWithRetry(
		fmt.Sprintf("EcacheInstanceModify(%s, %s)", tenantID, rq.ReplicationGroupId),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/modify", tenantID),
		rq, &rp, &conf)
}

// DuploEcacheUpgradeEngineRequest upgrades an existing Redis replication group to Valkey in place.
// ParameterGroupName is required by AWS when the replication group uses a custom parameter group:
// a valkey-family group must be passed in the same ModifyReplicationGroup call as the engine
// change, so it rides along here instead of the separate parameter-group modify.
type DuploEcacheUpgradeEngineRequest struct {
	Identifier          string `json:"Identifier"`
	TargetEngineVersion string `json:"TargetEngineVersion"`
	ParameterGroupName  string `json:"ParameterGroupName,omitempty"`
}

// EcacheInstanceUpgradeEngine calls the v3 endpoint that upgrades a Redis ECache instance to Valkey.
// The AWS modify is asynchronous and potentially disruptive; the engine is confirmed by reconciliation.
func (c *Client) EcacheInstanceUpgradeEngine(tenantID string, rq DuploEcacheUpgradeEngineRequest) ClientError {
	// The endpoint returns the in-progress ECacheDBInstanceDetails; absorb it into a map since the
	// authoritative state is fetched by a follow-up read.
	var rp map[string]interface{}
	// Like EcacheInstanceModify, this is a long-running AWS modify that can fail transiently with a
	// 400 while the cluster is still transitioning, so retry with backoff to match that pattern.
	conf := NewRetryConf()
	return c.postAPIWithRetry(
		fmt.Sprintf("EcacheInstanceUpgradeEngine(%s, %s)", tenantID, rq.Identifier),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/upgrade-engine", tenantID),
		&rq, &rp, &conf)
}

type LogDeliveryConfigurationUpdateItem struct {
	DestinationType    string              `json:"DestinationType,omitempty"`
	LogFormat          string              `json:"LogFormat,omitempty"`
	LogType            string              `json:"LogType,omitempty"`
	DestinationDetails *DestinationDetails `json:"DestinationDetails,omitempty"`
	Enabled            bool                `json:"Enabled"`
}

type DuplocloudEcacheLogDeliveryUpdateRequest struct {
	Identifier                    string `json:"Identifier"`
	LogDeliveryConfigurationsJson string `json:"LogDeliveryConfigurationsJson"`
}

func (c *Client) EcacheInstanceUpdateLogDelivery(tenantID, name string, rq DuplocloudEcacheLogDeliveryUpdateRequest) ClientError {
	return c.postAPI(
		fmt.Sprintf("EcacheInstanceUpdateLogDelivery(%s, duplo-%s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/ECacheInstanceUpdateLogDeliveryConfiguration", tenantID),
		&rq, nil)
}

func (c *Client) EcacheInstanceGet(tenantID, name string) (*DuploEcacheInstance, ClientError) {

	// Call the API.
	rp := DuploEcacheInstance{}
	conf := NewRetryConf()
	err := c.getAPIWithRetry(
		fmt.Sprintf("EcacheInstanceGet(%s, duplo-%s)", tenantID, name),
		fmt.Sprintf("v2/subscriptions/%s/ECacheDBInstance/duplo-%s", tenantID, name),
		&rp, &conf)
	if err != nil || rp.Identifier == "" {
		return nil, err
	}

	// Fill in the tenant ID and the name and return the object
	rp.TenantID = tenantID
	rp.Name = name
	return &rp, nil
}

type DuploEcacheGlobalPrimaryInstance struct {
	// NOTE: The TenantID field does not come from the backend - we synthesize it
	TenantID string `json:"-"`

	// NOTE: The Name field does not come from the backend - we synthesize it
	Name string `json:"Name"`

	Identifier               string `json:"Identifier"`
	CacheType                int    `json:"CacheType,omitempty"`
	EngineVersion            string `json:"EngineVersion,omitempty"`
	Size                     string `json:"Size,omitempty"`
	Replicas                 int    `json:"Replicas,omitempty"`
	ParameterGroupName       string `json:"ParameterGroupName,omitempty"`
	EnableClusterMode        bool   `json:"ClusteringEnabled,omitempty"`
	AutomaticFailoverEnabled bool   `json:"AutomaticFailoverEnabled,omitempty"`
	NumberOfShards           int    `json:"NoOfShards,omitempty"`
	IsGlobal                 bool   `json:"IsGlobal"`
	IsPrimary                bool   `json:"IsPrimary,omitempty"`
}

func (c *Client) DuploPrimaryEcacheCreate(tenantID string, rq *DuploEcacheInstance) ClientError {
	rp := map[string]interface{}{}
	return c.postAPI(
		fmt.Sprintf("DuploPrimaryEcacheCreate(%s, %s)", tenantID, rq.Name),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/globaldatastore/createprimary", tenantID),
		&rq,
		&rp,
	)
}

type DuploEcacheGlobalDatastore struct {
	Description              string `json:"GlobalReplicationGroupDescription"`
	GlobalReplicationGroupId string `json:"GlobalReplicationGroupIdSuffix"`
	PrimaryInstance          string `json:"PrimaryReplicationGroupId"`
}

type DuploEcacheGlobalDatastoreResponse struct {
	GlobalReplicationGroup struct {
		GlobalReplicationGroupId string `json:"GlobalReplicationGroupId"`
	} `json:"GlobalReplicationGroup,omitempty"`
	GlobalReplicationGroupId          string                         `json:"GlobalReplicationGroupId"`
	GlobalReplicationGroupDescription string                         `json:"GlobalReplicationGroupDescription"`
	Members                           []DuploEcacheReplicationMember `json:"Members,omitempty"`
	Status                            string                         `json:"Status"`
	ReplicationGroup                  struct {
		ReplicationGroupId string `json:"ReplicationGroupId"`
	} `json:"ReplicationGroup,omitempty"`
	ReplicationGroupId string `json:"ReplicationGroupId"`
}

type DuploEcacheReplicationMember struct {
	ReplicationGroupId     string `json:"ReplicationGroupId"`
	Role                   string `json:"Role"`
	Status                 string `json:"Status"`
	TenantId               string `json:"TenantId"`
	ReplicationGroupRegion string `json:"ReplicationGroupRegion"`
	KmsKeyId               string `json:"KmsKeyId"`
	AuthToken              string `json:"AuthToken"`
}

func (c *Client) DuploEcacheGlobalDatastoreCreate(tenantID string, rq *DuploEcacheGlobalDatastore) (*DuploEcacheGlobalDatastoreResponse, ClientError) {
	rp := DuploEcacheGlobalDatastoreResponse{}
	err := c.postAPI(
		fmt.Sprintf("DuploEcacheGlobalDatastoreCreate(%s,%s)", tenantID, rq.GlobalReplicationGroupId),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/globaldatastore", tenantID),
		&rq,
		&rp,
	)
	return &rp, err
}

func (c *Client) DuploEcacheGlobalDatastoreGet(tenantID, name string) (*DuploEcacheGlobalDatastoreResponse, ClientError) {

	// Call the API.
	rp := []DuploEcacheGlobalDatastoreResponse{}
	err := c.getAPI(
		fmt.Sprintf("EcacheInstanceGet(%s,%s)", tenantID, name),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/globaldatastore", tenantID),
		&rp)

	for _, gds := range rp {
		log.Println("Respnse of DuploEcacheGlobalDatastoreGet \n ", gds)
		if gds.GlobalReplicationGroupId == name {
			log.Println("Name ", name, " Status ", gds.Status)
			return &gds, nil
		}
	}
	return nil, err
}

func (c *Client) DuploEcacheGlobalDatastoreDelete(tenantID, name string) ClientError {
	var rp interface{}
	return c.deleteAPI(
		fmt.Sprintf("DuploEcacheGlobalDatastoreDelete(%s,%s)", tenantID, name),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/globaldatastore/%s", tenantID, name),
		&rp,
	)

}

type DuploEcacheReplicationGroup struct {
	Description              string `json:"GlobalReplicationGroupDescription"`
	GlobalReplicationGroupId string `json:"GlobalReplicationGroupId"`
	SecondaryTenantId        string `json:"TenantId"`
	ReplicationGroupId       string `json:"ReplicationGroupId"`
	KmsKeyId                 string `json:"KmsKeyId,omitempty"`
	AuthToken                string `json:"AuthToken,omitempty"`
	// MultiAZEnabled is inherited from the primary at create time so the secondary mirrors
	// the primary's Multi-AZ setting (the user never sets it on the secondary resource).
	// Pointer + omitempty so the field is only sent when the primary's value was resolved;
	// when inheritance can't be determined it is omitted rather than asserting a default.
	MultiAZEnabled *bool `json:"MultiAZEnabled,omitempty"`
}

func (c *Client) DuploEcacheReplicationGroupCreate(tenantID string, rq *DuploEcacheReplicationGroup) (*DuploEcacheGlobalDatastoreResponse, ClientError) {
	rp := DuploEcacheGlobalDatastoreResponse{}
	err := c.postAPI(
		fmt.Sprintf("DuploEcacheReplicationGroupCreate(%s,%s)", tenantID, rq.ReplicationGroupId),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/globaldatastore/associate", tenantID),
		&rq,
		&rp,
	)
	return &rp, err
}

func (c *Client) DuploEcacheReplicationGroupGet(tenantID, gDatastore, scTenantId, name string) (*DuploEcacheGlobalDatastoreResponse, *DuploEcacheReplicationMember, ClientError) {

	// Call the API.
	rp := []DuploEcacheGlobalDatastoreResponse{}
	err := c.getAPI(
		fmt.Sprintf("DuploEcacheReplicationGroupGet(%s,%s)", tenantID, name),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/globaldatastore", tenantID),
		&rp)

	for _, gds := range rp {
		if gds.GlobalReplicationGroupId == gDatastore {
			for _, m := range gds.Members {
				if m.ReplicationGroupId == name && scTenantId == m.TenantId {
					return &gds, &m, nil
				}
			}
		}
	}
	return nil, nil, err
}

func (c *Client) DuploEcacheReplicationGroupDisassociate(tenantID, secTenantId, glbDatastore, name string) ClientError {
	var rp interface{}
	req := map[string]interface{}{
		"GlobalReplicationGroupId": glbDatastore,
		"ReplicationGroupId":       name,
		"Region":                   secTenantId,
	}
	return c.postAPI(
		fmt.Sprintf("DuploEcacheReplicationGroupDisassociate(%s,%s,%s)", tenantID, glbDatastore, name),
		fmt.Sprintf("v3/subscriptions/%s/aws/ecache/globaldatastore/disassociate", tenantID),
		&req,
		&rp,
	)

}

// serverless valkey

type DuploValkeyServerless struct {
	Name                   string `json:"ServerlessCacheName"`
	Description            string `json:"Description"`
	Engine                 string `json:"Engine"`
	KMSKeyId               string `json:"KmsKeyId,omitempty"`
	EngineVersion          string `json:"MajorEngineVersion"`
	SnapshotRetentionLimit int    `json:"SnapshotRetentionLimit,omitempty"`
}

type DuploValkeyServerlessResponse struct {
	ARN                    string                         `json:"ARN"`
	CreateTime             string                         `json:"CreateTime"`
	DailySnapshotTime      string                         `json:"DailySnapshotTime"`
	Description            string                         `json:"Description"`
	Endpoint               *DuploValkeyServerlessEndpoint `json:"Endpoint"`
	Engine                 string                         `json:"Engine"`
	FullEngineVersion      string                         `json:"FullEngineVersion"`
	KmsKeyId               string                         `json:"KmsKeyId"`
	MajorEngineVersion     string                         `json:"MajorEngineVersion"`
	SecurityGroupIds       []string                       `json:"SecurityGroupIds"`
	ServerlessCacheName    string                         `json:"ServerlessCacheName"`
	SnapshotRetentionLimit int                            `json:"SnapshotRetentionLimit"`
	SubnetIds              []string                       `json:"SubnetIds"`
	Arn                    string                         `json:"Arn"`
	Status                 string                         `json:"Status"`
	ResourceType           int                            `json:"ResourceType"`
	Name                   string                         `json:"Name"`
}

type DuploValkeyServerlessEndpoint struct {
	Address string `json:"Address"`
	Port    int    `json:"Port"`
}

func (c *Client) DuploValkeyServerlessCreate(tenantID string, rq *DuploValkeyServerless) (*DuploValkeyServerlessResponse, ClientError) {
	rp := DuploValkeyServerlessResponse{}
	err := c.postAPI(
		fmt.Sprintf("DuploValkeyServerlessCreate(%s,%s)", tenantID, rq.Name),
		fmt.Sprintf("v3/subscriptions/%s/aws/valkey", tenantID),
		&rq,
		&rp,
	)
	return &rp, err
}

func (c *Client) DuploValkeyServerlessGet(tenantID, name string) (*DuploValkeyServerlessResponse, ClientError) {

	// Call the API.
	rp := DuploValkeyServerlessResponse{}
	err := c.getAPI(
		fmt.Sprintf("DuploValkeyServerlessGet(%s,%s)", tenantID, name),
		fmt.Sprintf("v3/subscriptions/%s/aws/valkey/%s", tenantID, name),
		&rp)

	return &rp, err
}

func (c *Client) DuploValkeyServerlessDelete(tenantID, name string) ClientError {
	return c.deleteAPI(
		fmt.Sprintf("DuploValkeyServerlessDelete(%s,%s)", tenantID, name),
		fmt.Sprintf("v3/subscriptions/%s/aws/valkey/%s", tenantID, name),
		nil)
}
