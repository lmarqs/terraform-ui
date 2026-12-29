# Scenario: the -var-file flag reaches the recorded plan and apply
#
# Pre-condition: launched as `tfui plan -var-file=prod.tfvars`, which opens the plan view.
#
# Expected: the recorded plan and apply commands both carry -var-file=prod.tfvars.

wait ready
wait view aws_instance.web
key a
wait view Are you sure
key y
