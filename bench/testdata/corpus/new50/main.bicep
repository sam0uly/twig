// Azure storage
param location string = 'eastus'
var prefix = 'twig'
resource sa 'Microsoft.Storage/storageAccounts@2023-01-01' = {
  name: prefix
  location: location
}
