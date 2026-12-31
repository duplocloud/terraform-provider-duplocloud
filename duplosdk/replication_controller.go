package duplosdk

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// DuploReplicationController represents a service in the Duplo SDK
type DuploReplicationController struct {
	Name                              string                 `json:"Name"`
	Replicas                          int                    `json:"Replicas"`
	ReplicasPrev                      int                    `json:"ReplicasPrev,omitempty"`
	ReplicasMatchingAsgName           string                 `json:"ReplicasMatchingAsgName,omitempty"`
	DnsPrfx                           string                 `json:"DnsPrfx"`
	ElbDnsName                        string                 `json:"ElbDnsName"`
	Fqdn                              string                 `json:"Fqdn"`
	FqdnEx                            string                 `json:"FqdnEx"`
	ParentDomain                      string                 `json:"ParentDomain"`
	IsInfraDeployment                 bool                   `json:"IsInfraDeployment,omitempty"`
	ForceStatefulSet                  bool                   `json:"ForceStatefulSet,omitempty"`
	IsDaemonset                       bool                   `json:"IsDaemonset,omitempty"`
	IsUniqueK8sNodeRequired           bool                   `json:"IsUniqueK8sNodeRequired"`
	ShouldSpreadAcrossZones           bool                   `json:"ShouldSpreadAcrossZones"`
	IsLBSyncedDeployment              bool                   `json:"IsLBSyncedDeployment,omitempty"`
	IsReplicaCollocationAllowed       bool                   `json:"IsReplicaCollocationAllowed,omitempty"`
	IsAnyHostAllowed                  bool                   `json:"IsAnyHostAllowed,omitempty"`
	IsCloudCredsFromK8sServiceAccount bool                   `json:"IsCloudCredsFromK8sServiceAccount,omitempty"`
	Volumes                           string                 `json:"Volumes,omitempty"`
	Template                          *DuploPodTemplate      `json:"Template,omitempty"`
	Tags                              *[]DuploKeyStringValue `json:"Tags,omitempty"`
	HPASpecs                          map[string]interface{} `json:"HPASpecs,omitempty"`
	Index                             int                    `json:"Index"`
	AppName                           string                 `json:"AppName,omitempty"`
	K8SWorkerOs                       *int                   `json:"K8SWorkerOs"`
}

// DuploPodTemplate represents a pod template in the Duplo SDK
type DuploPodTemplate struct {
	Name                  string                           `json:"Name"`
	Containers            *[]DuploPodContainer             `json:"Containers,omitempty"`
	Interfaces            *[]DuploPodInterface             `json:"Interfaces,omitempty"`
	AgentPlatform         int                              `json:"AgentPlatform"`
	Cloud                 int                              `json:"Cloud"`
	Volumes               string                           `json:"Volumes,omitempty"`
	Commands              []string                         `json:"Commands"`
	ApplicationUrl        string                           `json:"ApplicationUrl,omitempty"`
	SecondaryTenant       string                           `json:"SecondaryTenant,omitempty"`
	ExtraConfig           string                           `json:"ExtraConfig,omitempty"`
	OtherDockerConfig     string                           `json:"OtherDockerConfig,omitempty"`
	OtherDockerHostConfig string                           `json:"OtherDockerHostConfig,omitempty"`
	DeviceIds             []string                         `json:"DeviceIds"`
	BaseVersion           string                           `json:"BaseVersion,omitempty"`
	LbConfigsVersion      string                           `json:"LbConfigsVersion,omitempty"`
	ImageUpdateTime       string                           `json:"ImageUpdateTime,omitempty"`
	AllocationTags        string                           `json:"AllocationTags,omitempty"`
	IsReadOnly            bool                             `json:"IsReadOnly,omitempty"`
	LBCCount              int                              `json:"LBCCount,omitempty"`
	LBConfigurations      map[string]*DuploLbConfiguration `json:"LBConfigurations,omitempty"`
}

// DuploPodContainer represents a container within a pod template in the Duplo SDK
type DuploPodContainer struct {
	Name       string `json:"Name"`
	Image      string `json:"Image"`
	InstanceId string `json:"InstanceId,omitempty"`
	DockerId   string `json:"DockerId,omitempty"`
}

// DuploPodInterface represents a network interface within a pod template in the Duplo SDK
type DuploPodInterface struct {
	NetworkId       string `json:"NetworkId"`
	IpAddress       string `json:"IpAddress,omitempty"`
	ExternalAddress string `json:"ExternalAddress,omitempty"`
}

// DuploLbConfiguration represents an LB configuration in the Duplo SDK
type DuploLbConfiguration struct {
	TenantId                  string                    `json:"TenantId"`
	ReplicationControllerName string                    `json:"ReplicationControllerName"`
	LbType                    int                       `json:"LbType"`
	Protocol                  string                    `json:"Protocol"`
	Port                      string                    `json:"Port"`
	HostPort                  int                       `json:"HostPort"`
	ExternalPort              *int                      `json:"ExternalPort,omitempty"`
	TgCount                   int                       `json:"TgCount,omitempty"`
	IsInfraDeployment         bool                      `json:"IsInfraDeployment,omitempty"`
	DnsName                   string                    `json:"DnsName,omitempty"`
	CertificateArn            string                    `json:"CertificateArn,omitempty"`
	CloudName                 string                    `json:"CloudName,omitempty"`
	HealthCheckURL            string                    `json:"HealthCheckUrl,omitempty"`
	ExternalTrafficPolicy     string                    `json:"ExternalTrafficPolicy,omitempty"`
	BeProtocolVersion         string                    `json:"BeProtocolVersion,omitempty"`
	FrontendIP                string                    `json:"FrontendIp,omitempty"`
	IsInternal                bool                      `json:"IsInternal,omitempty"`
	ForHealthCheck            bool                      `json:"ForHealthCheck,omitempty"`
	IsNative                  bool                      `json:"IsNative,omitempty"`
	HealthCheckConfig         *DuploLbHealthCheckConfig `json:"HealthCheckConfig,omitempty"`
	LbIndex                   int                       `json:"LbIndex"`
	TgArn                     string                    `json:"TgArn,omitempty"`
	CustomCidrs               []string                  `json:"CustomCidrs,omitempty"`
	// Only for K8s services
	ExtraSelectorLabels   *[]DuploKeyStringValue `json:"ExtraSelectorLabels,omitempty"`
	SetIngressHealthCheck bool                   `json:"SetIngressHealthCheck,omitempty"`

	// Only for Azure and Lbtype 5
	HostNames *[]string `json:"HostNames,omitempty"`

	// TODO: DIPAddresses
	AllowGlobalAccess bool                `json:"AllowGlobalAccess,omitempty"`
	SkipHttpToHttps   bool                `json:"SkipHttpToHttps,omitempty"`
	AllocationIds     []string            `json:"AllocationIds,omitempty"`
	GcpSettings       *DuploLbGCPSettings `json:"GcpSettings"`
	EIPAllocationIds  []string            `json:"EIPAllocationIds,omitempty"`
	UseEIPFromPool    bool                `json:"UseEIPFromPool"`

	// AWS ELB security policy for the HTTPS (ALB) or TLS (NLB) listener; empty keeps the stored value.
	SslPolicy string `json:"SslPolicy,omitempty"`
}

type DuploLbGCPSettings struct {
	BackendConfigServiceTimeout  int     `json:"backendConfigServiceTimeout,omitempty"`
	EnableAccessLogs             bool    `json:"enableAccessLogs,omitempty"`
	SecurityPolicyId             string  `json:"securityPolicyId,omitempty"`
	TimeoutSec                   int     `json:"timeoutSec,omitempty"`
	ConnectionDrainingTimeoutSec int     `json:"connectionDrainingTimeoutSec,omitempty"`
	HttpToHttpsRedirect          bool    `json:"httpToHttpsRedirect,omitempty"`
	SessionAffinity              string  `json:"sessionAffinity,omitempty"`
	MaxRatePerEndpoint           float64 `json:"maxRatePerEndpoint,omitempty"`
}

// DuploPodLbConfiguration represents an LB configuration deletion request.
type DuploLbConfigurationDeleteRequest struct {
	ReplicationControllerName string `json:"ReplicationControllerName"`
	State                     string `json:"State"`
	Protocol                  string `json:"Protocol"`
	Port                      string `json:"Port"`
}

type DuploLbHealthCheckConfig struct {
	HealthyThresholdCount           int    `json:"HealthyThresholdCount"`
	UnhealthyThresholdCount         int    `json:"UnhealthyThresholdCount"`
	HealthCheckTimeoutSeconds       int    `json:"HealthCheckTimeoutSeconds"`
	LbHealthCheckIntervalSecondsype int    `json:"HealthCheckIntervalSeconds"`
	HttpSuccessCode                 string `json:"HttpSuccessCode,omitempty"`
	GrpcSuccessCode                 string `json:"GrpcSuccessCode,omitempty"`
}

type DuploLbConfigurationBulkUpdateRequest struct {
	TenantId         string                  `json:"TenantId"`
	Name             string                  `json:"Name"`
	LBConfigurations *[]DuploLbConfiguration `json:"LBConfigurations,omitempty"`
}

type DuploReplicationControllerCreateRequest struct {
	TenantId                          string                 `json:"TenantId"`
	Name                              string                 `json:"Name"`
	Image                             string                 `json:"DockerImage"`
	NetworkId                         string                 `json:"NetworkId"`
	Cloud                             int                    `json:"Cloud"`
	AgentPlatform                     int                    `json:"AgentPlatform"`
	Replicas                          int                    `json:"Replicas"`
	ReplicasMatchingAsgName           string                 `json:"ReplicasMatchingAsgName,omitempty"`
	ForceStatefulSet                  bool                   `json:"ForceStatefulSet,omitempty"`
	IsDaemonset                       bool                   `json:"IsDaemonset"`
	IsUniqueK8sNodeRequired           bool                   `json:"IsUniqueK8sNodeRequired"`
	ShouldSpreadAcrossZones           bool                   `json:"ShouldSpreadAcrossZones"`
	IsLBSyncedDeployment              bool                   `json:"IsLBSyncedDeployment"`
	IsReplicaCollocationAllowed       bool                   `json:"IsReplicaCollocationAllowed"`
	IsAnyHostAllowed                  bool                   `json:"IsAnyHostAllowed"`
	IsCloudCredsFromK8sServiceAccount bool                   `json:"IsCloudCredsFromK8sServiceAccount"`
	AllocationTags                    string                 `json:"AllocationTags,omitempty"`
	Volumes                           string                 `json:"Volumes,omitempty"`
	ExtraConfig                       string                 `json:"ExtraConfig,omitempty"`
	OtherDockerConfig                 string                 `json:"OtherDockerConfig,omitempty"`
	OtherDockerHostConfig             string                 `json:"OtherDockerHostConfig,omitempty"`
	Tags                              *[]DuploKeyStringValue `json:"Tags,omitempty"`
	HPASpecs                          map[string]interface{} `json:"HPASpecs,omitempty"`
	// TODO: Test this field
	Commands string `json:"Commands,omitempty"`

	// TODO: DeviceIds
	AppName     string `json:"AppName,omitempty"`
	K8SWorkerOs *int   `json:"K8SWorkerOs,omitempty"`
}

type DuploReplicationControllerUpdateRequest struct {
	Name                              string                 `json:"Name"`
	Image                             string                 `json:"DockerImage"`
	AgentPlatform                     int                    `json:"AgentPlatform"`
	Replicas                          int                    `json:"Replicas"`
	ReplicasMatchingAsgName           string                 `json:"ReplicasMatchingAsgName,omitempty"`
	ForceStatefulSet                  bool                   `json:"ForceStatefulSet,omitempty"`
	IsDaemonset                       bool                   `json:"IsDaemonset"`
	IsUniqueK8sNodeRequired           bool                   `json:"IsUniqueK8sNodeRequired"`
	ShouldSpreadAcrossZones           bool                   `json:"ShouldSpreadAcrossZones"`
	IsLBSyncedDeployment              bool                   `json:"IsLBSyncedDeployment"`
	IsReplicaCollocationAllowed       bool                   `json:"IsReplicaCollocationAllowed"`
	IsAnyHostAllowed                  bool                   `json:"IsAnyHostAllowed"`
	IsCloudCredsFromK8sServiceAccount bool                   `json:"IsCloudCredsFromK8sServiceAccount"`
	AllocationTags                    string                 `json:"AllocationTags,omitempty"`
	Volumes                           string                 `json:"Volumes,omitempty"`
	ExtraConfig                       string                 `json:"ExtraConfig,omitempty"`
	OtherDockerConfig                 string                 `json:"OtherDockerConfig,omitempty"`
	OtherDockerHostConfig             string                 `json:"OtherDockerHostConfig,omitempty"`
	HPASpecs                          map[string]interface{} `json:"HPASpecs,omitempty"`
	AppName                           string                 `json:"AppName,omitempty"`
}

type DuploReplicationControllerDeleteRequest struct {
	TenantId      string `json:"TenantId,omitempty"`
	Name          string `json:"Name"`
	NetworkId     string `json:"NetworkId,omitempty"`
	AgentPlatform int    `json:"AgentPlatform,omitempty"`
	Image         string `json:"DockerImage,omitempty"`
	State         string `json:"State"`
}

type DuploLbDnsRequest struct {
	ReplicationControllerName string `json:"ReplicationControllerName"`
	DnsPrfx                   string `json:"Name"`
	State                     string `json:"State,omitempty"`
}

type DuploLbWafUpdateRequest struct {
	ReplicationControllerName string `json:"RoleName"`
	WebAclId                  string `json:"WebACLId"`
	State                     string `json:"State,omitempty"`
	IsEcsLB                   bool   `json:"IsEcsLB"`
	IsPassThruLB              bool   `json:"IsPassThruLB"`
}

// ReplicationControllerList retrieves a list of replication controllers via the Duplo API.
func (c *Client) ReplicationControllerList(tenantID string) (*[]DuploReplicationController, ClientError) {
	var rp []DuploReplicationController
	err := c.getAPI(fmt.Sprintf("ReplicationControllerList(%s)", tenantID),
		fmt.Sprintf("subscriptions/%s/GetReplicationControllers", tenantID),
		&rp)
	if err != nil {
		return nil, err
	}
	return &rp, nil
}

// ReplicationControllerGet retrieves a replication controller via the Duplo API.
// It tries the v3 endpoint first; on 404 it falls back to GetReplicationControllerApiByName.
func (c *Client) ReplicationControllerGet(tenantID, name string) (*DuploReplicationController, ClientError) {
	var rp DuploReplicationController
	err := c.getAPI(
		fmt.Sprintf("ReplicationControllerGet(%s, %s)", tenantID, name),
		fmt.Sprintf("v3/subscriptions/%s/replicationcontroller/%s", tenantID, name),
		&rp)
	if err != nil {
		if err.Status() != 404 && err.Status() != 405 {
			return nil, err
		}
		return c.replicationControllerGetFallback(tenantID, name)
	}

	if rp.Name == "" {
		return nil, nil
	}

	return &rp, nil
}

func (c *Client) replicationControllerGetFallback(tenantID, name string) (*DuploReplicationController, ClientError) {
	list, err := c.ReplicationControllerList(tenantID)
	if err != nil {
		return nil, err
	}
	for i := range *list {
		if (*list)[i].Name == name {
			return &(*list)[i], nil
		}
	}
	return nil, nil
}

func (c *Client) ReplicationControllerExists(tenantID, name string) (bool, ClientError) {
	rp, err := c.ReplicationControllerGet(tenantID, name)
	if err != nil {
		return false, err
	}

	return rp != nil, nil
}

// ReplicationControllerCreate creates a replication controller via the Duplo API.
func (c *Client) ReplicationControllerCreate(tenantID string, rq *DuploReplicationControllerCreateRequest) ClientError {
	if rq.NetworkId == "" {
		rq.NetworkId = "default"
	}
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerCreate(%s, %s)", tenantID, rq.Name),
		fmt.Sprintf("subscriptions/%s/ReplicationControllerUpdate", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerUpdate updates a replication controller via the Duplo API.
// It tries the v3 endpoint first; on 404 it falls back to ReplicationControllerChangeAll.
func (c *Client) ReplicationControllerUpdate(tenantID string, rq *DuploReplicationControllerUpdateRequest) ClientError {
	err := c.putAPI(
		fmt.Sprintf("ReplicationControllerUpdate(%s, %s)", tenantID, rq.Name),
		fmt.Sprintf("v3/subscriptions/%s/replicationcontroller", tenantID),
		&rq,
		nil,
	)
	if err != nil {
		if err.Status() != 404 && err.Status() != 405 {
			return err
		}
		return c.replicationControllerUpdateFallback(tenantID, rq)
	}
	return nil
}

func (c *Client) replicationControllerUpdateFallback(tenantID string, rq *DuploReplicationControllerUpdateRequest) ClientError {
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerUpdate(%s, %s)", tenantID, rq.Name),
		fmt.Sprintf("subscriptions/%s/ReplicationControllerChangeAll", tenantID),
		&rq,
		nil,
	)
}

func (c *Client) ReplicationControllerDeleteFallback(tenantID string, rq *DuploReplicationControllerDeleteRequest) ClientError {
	rq.TenantId = tenantID
	rq.State = "delete"
	if rq.NetworkId == "" {
		rq.NetworkId = "default"
	}

	return c.postAPI(
		fmt.Sprintf("ReplicationControllerDelete(%s, %s)", tenantID, rq.Name),
		fmt.Sprintf("subscriptions/%s/ReplicationControllerUpdate", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerDelete deletes a replication controller via the Duplo API.
func (c *Client) ReplicationControllerDelete(tenantID string, rq *DuploReplicationControllerDeleteRequest) ClientError {
	return c.deleteAPI(
		fmt.Sprintf("ReplicationControllerDelete(%s, %s)", tenantID, rq.Name),
		fmt.Sprintf("v3/subscriptions/%s/replicationcontroller/%s", tenantID, rq.Name),
		nil,
	)
}

// LbConfigurationList retrieves a list of LB configurations for all replication controllers in the given tenant.
func (c *Client) LbConfigurationList(tenantID string) (*[]DuploLbConfiguration, ClientError) {
	var rp []DuploLbConfiguration
	err := c.getAPI(fmt.Sprintf("LbConfigurationList(%s)", tenantID),
		fmt.Sprintf("subscriptions/%s/GetLBConfigurations", tenantID),
		&rp)
	if err != nil {
		return nil, err
	}
	return &rp, nil
}

// ReplicationControllerLbConfigurationList retrieves a list of LB configurations for a specific replication controller in the given tenant.
func (c *Client) ReplicationControllerLbConfigurationList(tenantID string, name string) (*[]DuploLbConfiguration, ClientError) {
	rp, err := c.ReplicationControllerGet(tenantID, name)
	if err != nil {
		return nil, err
	}
	if rp == nil || rp.Template == nil {
		return &[]DuploLbConfiguration{}, nil
	}

	lbs := make([]DuploLbConfiguration, 0, len(rp.Template.LBConfigurations))
	for _, lb := range rp.Template.LBConfigurations {
		lbs = append(lbs, *lb)
	}
	// Template.LBConfigurations is a map, so iteration order is randomized per read. The legacy
	// GetLBConfigurations endpoint returned a stable array; without a deterministic order here,
	// lbconfigs[N] references flap between plan and apply ("Provider produced inconsistent
	// final plan").
	sortLbConfigurations(lbs)
	if err := c.populateLbRuntimeFields(tenantID, name, lbs); err != nil {
		return nil, err
	}
	return &lbs, nil
}

// sortLbConfigurations orders LB configs by LbIndex (assigned in creation order by the backend),
// falling back to LbType/Protocol/Port for portals where LbIndex is not populated.
func sortLbConfigurations(lbs []DuploLbConfiguration) {
	sort.SliceStable(lbs, func(i, j int) bool {
		if lbs[i].LbIndex != lbs[j].LbIndex {
			return lbs[i].LbIndex < lbs[j].LbIndex
		}
		if lbs[i].LbType != lbs[j].LbType {
			return lbs[i].LbType < lbs[j].LbType
		}
		if lbs[i].Protocol != lbs[j].Protocol {
			return lbs[i].Protocol < lbs[j].Protocol
		}
		return lbs[i].Port < lbs[j].Port
	})
}

// populateLbRuntimeFields overlays runtime-only fields (DnsName, FrontendIP, CloudName,
// BeProtocolVersion) onto LB configs read from the v3 replication controller endpoint, which
// returns the stored template without them. The legacy GetLBConfigurations endpoint populates
// these at read time.
func (c *Client) populateLbRuntimeFields(tenantID, name string, lbs []DuploLbConfiguration) ClientError {
	if len(lbs) == 0 {
		return nil
	}
	allLbs, err := c.LbConfigurationList(tenantID)
	if err != nil {
		if err.Status() == 404 || err.Status() == 405 {
			return nil
		}
		return err
	}
	if allLbs == nil {
		return nil
	}

	// LbIndex can be zero across configs on portals without the UseLbIndex feature, so match on
	// a composite key. Both lists serialize the same backend objects, so the keys line up exactly.
	lbKey := func(lb *DuploLbConfiguration) string {
		return fmt.Sprintf("%d/%s/%s/%d", lb.LbType, lb.Protocol, lb.Port, lb.LbIndex)
	}
	runtimeLbs := make(map[string]*DuploLbConfiguration, len(lbs))
	for i := range *allLbs {
		lb := &(*allLbs)[i]
		if lb.ReplicationControllerName == name {
			runtimeLbs[lbKey(lb)] = lb
		}
	}
	for i := range lbs {
		if src, ok := runtimeLbs[lbKey(&lbs[i])]; ok {
			lbs[i].DnsName = src.DnsName
			lbs[i].FrontendIP = src.FrontendIP
			lbs[i].CloudName = src.CloudName
			lbs[i].BeProtocolVersion = src.BeProtocolVersion
		}
	}
	return nil
}

// ReplicationControllerLbConfigurationBulkUpdate bulk updates a replication controller's lb configuration via the Duplo API.
func (c *Client) ReplicationControllerLbConfigurationBulkUpdate(tenantID, name string, list *[]DuploLbConfiguration) ClientError {
	rq := DuploLbConfigurationBulkUpdateRequest{
		TenantId:         tenantID,
		Name:             name,
		LBConfigurations: list,
	}
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerLbConfigurationBulkUpdate(%s, %s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/LBconfigurationBulkUpdate", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerLbConfigurationUpdate creates or updates a replication controller LB via the Duplo API.
func (c *Client) ReplicationControllerLbConfigurationUpdate(tenantID, name string, rq *DuploLbConfiguration) ClientError {
	rq.ReplicationControllerName = name
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerLbConfigurationUpdate(%s, %s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/LBConfigurationUpdate", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerLbConfigurationDelete deletes a replication controller LB via the Duplo API.
func (c *Client) ReplicationControllerLbConfigurationDelete(tenantID, name string, rq *DuploLbConfigurationDeleteRequest) ClientError {
	rq.State = "delete'"
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerLbConfigurationUpdate(%s, %s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/LBConfigurationUpdate", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerLbConfigurationDeleteAll deletes all LB configurations for a replication controller.
func (c *Client) ReplicationControllerLbConfigurationDeleteAll(tenantID, name string) ClientError {
	lbs, err := c.ReplicationControllerLbConfigurationList(tenantID, name)
	if err != nil {
		return err
	}

	for _, lb := range *lbs {
		err = c.ReplicationControllerLbConfigurationDelete(tenantID, lb.ReplicationControllerName, &DuploLbConfigurationDeleteRequest{
			Protocol: lb.Protocol,
			Port:     lb.Port,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// ReplicationControllerLbWafGet gets a replication controller LB's WAF ACL ID via the Duplo API.
func (c *Client) ReplicationControllerLbWafGet(tenantID, name string) (string, ClientError) {
	wafAclId := ""

	_, err := RetryWithExponentialBackoff(func() (interface{}, ClientError) {
		err := c.getAPI(
			fmt.Sprintf("ReplicationControllerLbGetWaf(%s, %s)", tenantID, name),
			fmt.Sprintf("subscriptions/%s/GetWafInLb/%s", tenantID, name),
			&wafAclId,
		)
		return &wafAclId, err
	},
		RetryConfig{
			MinDelay:  1 * time.Second,
			MaxDelay:  5 * time.Second,
			MaxJitter: 2000,
			Timeout:   60 * time.Second,
			IsRetryable: func(error ClientError) bool {
				return error.Status() == 400 || error.Status() == 500 || strings.Contains(error.Error(), "context deadline exceeded")
			},
		})
	return wafAclId, err
}

// ReplicationControllerLbWafUpdate creates or updates a replication controller LB's WAF ACL ID via the Duplo API.
func (c *Client) ReplicationControllerLbWafUpdate(tenantID, name string, rq *DuploLbWafUpdateRequest) ClientError {
	rq.ReplicationControllerName = name
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerLbWafUpdate(%s, %s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/UpdateWafInLb", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerLbWafDelete deletes a replication controller LB's WAF ACL ID via the Duplo API.
func (c *Client) ReplicationControllerLbWafDelete(tenantID, name string, rq *DuploLbWafUpdateRequest) ClientError {
	rq.State = "delete"
	rq.ReplicationControllerName = name
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerLbWafDelete(%s, %s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/UpdateWafInLb", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerLbDnsUpdate creates or updates a replication controller LB's DNS prefix via the Duplo API.
func (c *Client) ReplicationControllerLbDnsUpdate(tenantID, name string, rq *DuploLbDnsRequest) ClientError {
	rq.ReplicationControllerName = name
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerLbDnsUpdate(%s, %s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/DnsNameUpdate", tenantID),
		&rq,
		nil,
	)
}

// ReplicationControllerLbDnsDelete deletes a replication controller LB's DNS prefix via the Duplo API.
func (c *Client) ReplicationControllerLbDnsDelete(tenantID, name string) ClientError {
	rq := &DuploLbDnsRequest{
		ReplicationControllerName: name,
		State:                     "delete",
	}
	return c.postAPI(
		fmt.Sprintf("ReplicationControllerLbDnsUpdate(%s, %s)", tenantID, name),
		fmt.Sprintf("subscriptions/%s/DnsNameUpdate", tenantID),
		&rq,
		nil,
	)
}
