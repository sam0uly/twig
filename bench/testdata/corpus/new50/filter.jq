# Transform items
def active: select(.enabled == true);
.items[] | active | {name: .name, count: (.count + 1)}
