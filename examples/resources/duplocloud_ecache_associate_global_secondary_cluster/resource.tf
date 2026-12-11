resource "duplocloud_tenant" "myapp" {
  account_name = "myapp"
  plan_id      = "default"
}


resource "duplocloud_ecache_instance" "re" {
  tenant_id                  = duplocloud_tenant.myapp.tenant_id
  name                       = "redp11"
  cache_type                 = 0
  replicas                   = 2
  size                       = "cache.r6g.large"
  engine_version             = "6.0"
  enable_cluster_mode        = true
  number_of_shards           = 2
  automatic_failover_enabled = true
  encryption_in_transit      = true
  encryption_at_rest         = true
  kms_key_id                 = "ebdc0518-e512-4cf8-b09a-5cbf2797a736"
  auth_token                 = "qasxdqwdqadasdqxqwqwsxqswdsqxqwxqwxwqqw"
}

resource "duplocloud_ecache_global_datastore" "gds" {
  tenant_id                     = duplocloud_tenant.myapp.tenant_id
  primary_instance_name         = duplocloud_ecache_instance.re.identifier
  global_replication_group_name = "ggrp11"
  description                   = "global datastore"
}



resource "duplocloud_ecache_associate_global_secondary_cluster" "rg" {
  tenant_id              = duplocloud_tenant.myapp.tenant_id
  secondary_tenant_id    = "5e9a6dd5-001e-45a0-af67-777da8a9584b"
  global_datastore_id    = duplocloud_ecache_global_datastore.gds.fullname
  description            = "secondary cluster"
  secondary_cluster_name = "red11sc"
  secondary_kms_key      = "3425fe44-70ad-4eb0-b737-0655ff80d8ae"
  auth_token             = "qasxdqwdqadasdqxqwqwsxqswdsqxqwxqwxwqqw"

  # Snapshot settings for the secondary cluster (configurable independently of the primary).
  snapshot_retention_limit     = 7
  snapshot_window              = "05:00-09:00"
  preferred_maintenance_window = "sun:23:00-mon:01:30"
}
