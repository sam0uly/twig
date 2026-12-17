# Puppet manifest
class web::server (
  String $port = '8080',
  Boolean $ssl = true,
) {
  package { 'nginx':
    ensure => installed,
  }
}
