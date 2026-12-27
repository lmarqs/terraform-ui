# Import: bring a declared resource into the state
# starts at: State Browser (
wait view Home
key s
wait view terraform_data.api
sleep 900ms
key n
sleep 500ms
key backspace
key backspace
key backspace
sleep 200ms
type cache
sleep 500ms
key enter
sleep 400ms
type cache-01
sleep 500ms
key enter
sleep 1200ms
key y
wait view Imported
sleep 3s
