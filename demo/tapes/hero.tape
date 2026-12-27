# Hero demo: full workflow (home → plan → pin → review → confirmation)
resize 80 20
wait ready
sleep 500ms

# Navigate to plan
key p
wait ready
sleep 1s

# Scroll through the changes
key down
sleep 300ms
key down
sleep 300ms
key down
sleep 300ms

# Inspect a resource (expand details)
key enter
sleep 1.5s

# Back to list
key esc
sleep 300ms

# Pin the critical RDS destroy as a target
key down
sleep 200ms
key down
sleep 200ms
key down
sleep 200ms
key down
sleep 200ms
key down
sleep 200ms
key down
sleep 200ms
key space
sleep 800ms

# Pin the new DB too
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
assert view Are you sure
