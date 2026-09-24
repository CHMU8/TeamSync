import java.net.URI;
import java.sql.DriverManager;

// Local verification helper. It refuses remote hosts and non-test database names.
class PrepareLocalDatabase {
    public static void main(String[] args) throws Exception {
        if (args.length != 3) throw new IllegalArgumentException("Expected JDBC URL, user, and test database name");
        URI uri = URI.create(args[0].substring("jdbc:".length()));
        if (!"127.0.0.1".equals(uri.getHost()) || !args[2].matches("teamsync_test_[a-z0-9_]+")) {
            throw new IllegalArgumentException("Only isolated loopback test databases are allowed");
        }
        try (var connection = DriverManager.getConnection(args[0], args[1], ""); var statement = connection.createStatement()) {
            statement.execute("CREATE DATABASE " + args[2]);
        }
    }
}
