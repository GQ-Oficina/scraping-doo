(function (window, document, undefined) {
    
    /**
     * Provider Login custom event
     * Should be used in conjunction with polyfill Internet Explorer
     * @param name
     * @returns {string}
     */
    function getCookieValue(name) {
        var v = document.cookie.match('(^|[^;]+)\\s*' + name + '\\s*=\\s*([^;]+)');
        return v ? v.pop() : '';
    }

    var provider = getCookieValue('provider_login_success');

    if (provider.length) {
        var event = new CustomEvent('provider_login_success', {detail: {provider: provider}});
        document.dispatchEvent(event);
        document.cookie = 'provider_login_success=; expires=Thu, 01 Jan 1970 00:00:00 UTC; path=/; domain=.' + window.location.hostname + ';';
    }

})(window, document);