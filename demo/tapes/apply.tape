# Apply: pin a resource, review the plan, then confirm
# starts at: Plan (
resize 80 20
wait ready
sleep 300ms

# Open plan view
key p
wait ready
sleep 1s

# Pin a resource
key down
sleep 200ms
key down
sleep 200ms
key space
sleep 800ms

# Ask to apply: the plan shows again for review
key a
sleep 2s

# Ask again on that plan: the confirmation
key a
sleep 1.5s

# Confirm
key y
sleep 2s
