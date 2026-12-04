# E1 Seeding 
Generally the Tenant 1 is the admin tenant. Later when we have a SAAS it is where all the other tenants are managed. But it can also be used as a test environment since all regualr functionality is availabel as well. 
1. In plan (Description: Default Admin Plan, active: false) and customer (Admin) seeding as direct database operations.
2. Create the tenant through TenantService.CreateTenantWithoutBucket or CreateTenant, so tenant.created is published. Let the tenant.created handlers:
   - Register every module’s template contracts.
   - Seed each module’s default tenant templates.
3. Create the organization through OrganizationService, matching normal domain behavior.
4. Create the initial user through AuthService.SaveUser, not direct db.Create. When SaveUser detects a new user, publish user.created
   - Let the calendar module handle user.created and create the default calendar.

This should reuse the domain services, rather than making an internal HTTP registration request. Startup must retain the initialized module registry and active event bus.

As data for the seeding it uses env vars:
TENANT_NAME=
ADMIN_NAME=
ADMIN_EMAIL=
ADMIN_PASSWORD=
