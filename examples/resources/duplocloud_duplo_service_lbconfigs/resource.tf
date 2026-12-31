resource "duplocloud_tenant" "myapp" {
  account_name = "myapp"
  plan_id      = "default"
}

# Deploy NGINX using Duplo's native container agent, and configure a load balancer.
resource "duplocloud_duplo_service" "myservice" {
  tenant_id = duplocloud_tenant.myapp.tenant_id

  name           = "myservice"
  agent_platform = 0 # Duplo native container agent
  docker_image   = "nginx:latest"
  replicas       = 1
}
resource "duplocloud_duplo_service_lbconfigs" "myservice" {
  tenant_id                   = duplocloud_duplo_service.myservice.tenant_id
  replication_controller_name = duplocloud_duplo_service.myservice.name

  lbconfigs {
    external_port            = 80
    health_check_url         = "/"
    is_native                = false
    lb_type                  = 1 # Application load balancer
    port                     = "80"
    protocol                 = "HTTP"
    backend_protocol_version = "HTTP1"
    health_check {
      healthy_threshold   = 4
      unhealthy_threshold = 4
      timeout             = 30
      interval            = 50
      http_success_codes  = "200-399"
    }
  }
}


resource "duplocloud_duplo_service_lbconfigs" "myservice2" {
  tenant_id                   = duplocloud_duplo_service.myservice.tenant_id
  replication_controller_name = duplocloud_duplo_service.myservice.name

  lbconfigs {
    external_port            = 80
    health_check_url         = "/"
    is_native                = false
    lb_type                  = 1 # Application load balancer
    port                     = "80"
    protocol                 = "HTTPS"
    certificate_arn          = "certificate:arn"
    ssl_policy               = "ELBSecurityPolicy-TLS13-1-2-Res-PQ-2025-09" # optional, requires certificate_arn
    backend_protocol_version = "HTTP2"
    health_check {
      healthy_threshold   = 4
      unhealthy_threshold = 4
      timeout             = 30
      interval            = 50
      http_success_codes  = "200-399"
    }
  }
}

//Example to attach elastic ips to public NLB
resource "duplocloud_duplo_service_lbconfigs" "myservice" {
  tenant_id                   = duplocloud_duplo_service.myservice.tenant_id
  replication_controller_name = duplocloud_duplo_service.myservice.name

  lbconfigs {
    external_port   = 443
    is_native       = false
    lb_type         = 6
    port            = "3027"
    protocol        = "tcp"
    is_internal     = false
    eip_allocations = ["eipalloc-0448f756b404093cb", "eipalloc-0b700a23ac3f2522d"]
  }

}

//Example to set backendconfig timeout for alb applicable for gcp cloud
resource "duplocloud_duplo_service_lbconfigs" "echo_config" {
  tenant_id                   = duplocloud_duplo_service.myservice.tenant_id
  replication_controller_name = duplocloud_duplo_service.myservice.name
  lbconfigs {
    external_port    = 80
    health_check_url = "/me"
    is_native        = true
    lb_type          = 1
    port             = "80"
    protocol         = "HTTP"
    health_check {
      healthy_threshold   = 4
      unhealthy_threshold = 4
      timeout             = 30
      interval            = 50
      http_success_codes  = "200-399"
    }
    backend_config_timeout_sec = 70
    set_ingress_health_check   = true
  }
}
