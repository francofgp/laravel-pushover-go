<?php

// Runs each case in compat/cases.json through the PHP package and writes what it sent, threw or
// dispatched to compat/fixtures/<case>.json. The Go test in compat_test.go replays the same cases.
//
// Run from the repository root: php -d extension=exif compat/php/generate.php

require __DIR__.'/vendor/autoload.php';

use GuzzleHttp\Client;
use GuzzleHttp\Exception\ConnectException;
use GuzzleHttp\HandlerStack;
use GuzzleHttp\Middleware;
use GuzzleHttp\Promise\Create;
use GuzzleHttp\Psr7\Request;
use GuzzleHttp\Psr7\Response;
use Illuminate\Events\Dispatcher;
use Illuminate\Notifications\Events\NotificationFailed;
use Illuminate\Notifications\Notification;
use NotificationChannels\Pushover\Pushover;
use NotificationChannels\Pushover\PushoverChannel;
use NotificationChannels\Pushover\PushoverMessage;
use NotificationChannels\Pushover\PushoverReceiver;

const TOKEN = 'global-application-token';

class CompatNotifiable
{
    public function __construct(public mixed $route) {}

    public function routeNotificationFor($channel)
    {
        return $this->route;
    }

    public function getKey()
    {
        return 1;
    }
}

class CompatNotification extends Notification
{
    public function __construct(public array $calls) {}

    public function toPushover($notifiable)
    {
        return apply_calls(PushoverMessage::class, $this->calls);
    }
}

function apply_calls(string $class, array $calls): object
{
    [$first, $rest] = [$calls[0], array_slice($calls, 1)];
    $method = array_shift($first);
    $object = $method === '__construct' ? new $class(...$first) : $class::$method(...$first);

    foreach ($rest as $call) {
        $method = array_shift($call);
        $object = $object->$method(...$call);
    }

    return $object;
}

/** The form fields and files of a multipart body, in the order they were sent. */
function parse_multipart(string $contentType, string $body): array
{
    preg_match('/boundary=("?)([^";]+)\1/', $contentType, $match);
    $fields = [];
    $files = [];

    foreach (explode('--'.$match[2], $body) as $part) {
        if (! str_contains($part, "\r\n\r\n")) {
            continue;
        }

        [$head, $contents] = explode("\r\n\r\n", ltrim($part, "\r\n"), 2);
        $contents = substr($contents, 0, -2);
        preg_match('/name="([^"]*)"/', $head, $name);
        preg_match('/filename="([^"]*)"/', $head, $filename);
        preg_match('/Content-Type: ([^\r\n]+)/i', $head, $type);

        if ($filename) {
            $files[] = [
                'name' => $name[1],
                'filename' => $filename[1],
                'content_type' => $type[1] ?? null,
                'size' => strlen($contents),
                'sha256' => hash('sha256', $contents),
            ];
        } else {
            $fields[] = [$name[1], $contents];
        }
    }

    return [$fields, $files];
}

$root = dirname(__DIR__, 2);
chdir($root);
$cases = json_decode(file_get_contents("$root/compat/cases.json"), true, flags: JSON_THROW_ON_ERROR);
@mkdir("$root/compat/fixtures");

foreach ($cases as $case) {
    $history = [];
    $response = $case['response'] ?? ['status' => 200, 'body' => '{"status":1,"request":"647d2300-702c-4b38-8b2f-d56326ae460b"}'];
    // Pushover answers the POST; anything else (the package downloading an image path that isn't
    // a file) is a 404.
    $handler = function (Psr\Http\Message\RequestInterface $request) use ($response) {
        if ($request->getMethod() !== 'POST') {
            return Create::promiseFor(new Response(404));
        }

        return $response === 'connection_failure'
            ? Create::rejectionFor(new ConnectException('cURL error 7: Failed to connect to api.pushover.net port 443', $request))
            : Create::promiseFor(new Response($response['status'], ['Content-Type' => 'application/json'], $response['body']));
    };
    $stack = HandlerStack::create($handler);
    $stack->push(Middleware::history($history));

    $events = new Dispatcher;
    $dispatched = [];
    $events->listen(NotificationFailed::class, function (NotificationFailed $event) use (&$dispatched) {
        $dispatched[] = ['class' => 'NotificationFailed', 'channel' => $event->channel, 'data' => $event->data];
    });

    $route = is_array($case['route']) ? apply_calls(PushoverReceiver::class, $case['route']) : $case['route'];
    $channel = new PushoverChannel(new Pushover(new Client(['handler' => $stack]), TOKEN), $events);

    $error = null;
    try {
        $channel->send(new CompatNotifiable($route), new CompatNotification($case['message']));
    } catch (Throwable $exception) {
        $error = ['class' => (new ReflectionClass($exception))->getShortName(), 'message' => $exception->getMessage()];
    }

    $request = null;
    $posts = array_values(array_filter($history, fn ($entry) => $entry['request']->getMethod() === 'POST'));
    if ($posts) {
        $sent = $posts[0]['request'];
        [$fields, $files] = parse_multipart($sent->getHeaderLine('Content-Type'), (string) $sent->getBody());
        $request = [
            'method' => $sent->getMethod(),
            'url' => (string) $sent->getUri(),
            'fields' => $fields,
            'files' => $files,
        ];
    }

    $fixture = [
        'name' => $case['name'],
        'about' => $case['about'],
        'php' => [
            'php' => PHP_MAJOR_VERSION.'.'.PHP_MINOR_VERSION,
            'laravel-notification-channels/pushover' => Composer\InstalledVersions::getPrettyVersion('laravel-notification-channels/pushover'),
            'guzzlehttp/guzzle' => Composer\InstalledVersions::getPrettyVersion('guzzlehttp/guzzle'),
        ],
        'token' => TOKEN,
        'message' => $case['message'],
        'route' => $case['route'],
        'response' => $case['response'] ?? null,
        'request' => $request,
        'error' => $error,
        'events' => $dispatched,
    ];

    file_put_contents(
        "$root/compat/fixtures/{$case['name']}.json",
        json_encode($fixture, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE)."\n"
    );
    echo "{$case['name']}\n";
}
