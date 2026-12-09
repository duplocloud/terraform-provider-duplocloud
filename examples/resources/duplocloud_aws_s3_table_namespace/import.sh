# Example: Importing an existing S3 table namespace for an AWS resource
#  - *TENANT_ID* is the tenant GUID
#  - *TABLE_BUCKET_NAME* is the full name of the S3 table bucket.
#  - *NAMESPACE_NAME* is the name of the S3 table namespace.
#
terraform import duplocloud_aws_s3_table_namespace.namespace *TENANT_ID*/*TABLE_BUCKET_NAME*/*NAMESPACE_NAME*
