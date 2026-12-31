resource "duplocloud_tenant" "myapp" {
  account_name = "myapp"
  plan_id      = "default"
}

resource "duplocloud_ecs_task_definition" "myservice" {
  # ... see the documentation for the ECS task definition resource ...
}


# Deploy NGINX using ECS
resource "duplocloud_ecs_service" "myservice" {
  tenant_id       = duplocloud_tenant.myapp.tenant_id
  name            = "myecsservice"
  task_definition = duplocloud_ecs_task_definition.myservice.arn
  replicas        = 2
  load_balancer {
    lb_type              = 1
    port                 = "8080"
    external_port        = 80
    protocol             = "HTTP"
    enable_access_logs   = false
    drop_invalid_headers = true
    health_check_url     = "https://example.healthcheckurl.com/healthcheck"
    target_group_count   = 1
  }
}

# Example to create ecs service having asg as capacity_provider, for asg created with agent platform ecs
resource "duplocloud_ecs_service" "myservice" {
  tenant_id       = duplocloud_tenant.myapp.tenant_id
  name            = "myservice"
  task_definition = duplocloud_ecs_task_definition.myservice.arn
  replicas        = 1
  capacity_provider_strategy {
    base              = 0
    weight            = 1
    capacity_provider = "<asg-fullname>"
  }
}


resource "duplocloud_ecs_service" "myservice" {
  tenant_id       = duplocloud_tenant.myapp.tenant_id
  name            = "myservice"
  task_definition = duplocloud_ecs_task_definition.myservice.arn
  replicas        = 1
  capacity_provider_strategy {
    base              = 0
    weight            = 1
    capacity_provider = "<asg-fullname>"
  }
  deployment_configuration {
    minimum_healthy_percent  = 20
    maximum_percent          = 100
    enable_circuit_breaker   = true
    rollback_circuit_breaker = true
    alarms {
      enable   = true
      rollback = true
      names    = ["<cloudwatch-alarm-name>"]
    }
  }
}

resource "duplocloud_ecs_service" "myservice" {
  tenant_id       = duplocloud_tenant.myapp.tenant_id
  name            = "myservice"
  task_definition = duplocloud_ecs_task_definition.myservice.arn
  replicas        = 1
  capacity_provider_strategy {
    base              = 0
    weight            = 1
    capacity_provider = "duploservices-sep8-forecs"
  }
  placement_strategy {
    type  = "binpack"
    field = "cpu"
  }
  placement_strategy {
    type  = "spread"
    field = "instanceId"
  }

  placement_constraint {
    type       = "memberOf"
    expression = "attribute:ecs.instance-type =~ t3.*"
  }
}

# Example to create ecs service behind an HTTPS ALB listener with a custom TLS security policy
resource "duplocloud_ecs_service" "myservice_https" {
  tenant_id       = duplocloud_tenant.myapp.tenant_id
  name            = "myecsservicehttps"
  task_definition = duplocloud_ecs_task_definition.myservice.arn
  replicas        = 2
  load_balancer {
    lb_type            = 1
    port               = "8080"
    external_port      = 443
    protocol           = "HTTPS"
    certificate_arn    = "<acm-certificate-arn>"
    ssl_policy         = "ELBSecurityPolicy-TLS13-1-2-Res-PQ-2025-09"
    health_check_url   = "/healthcheck"
    target_group_count = 1
  }
}
