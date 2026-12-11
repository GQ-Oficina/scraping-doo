/**
 * Keyword search typeahead
 */
;(function () {
    var keywordEngine = new Bloodhound({
        remote: {
            url: '/ajax.php?action=keywords2&query=%QUERY%',
            wildcard: '%QUERY%'
        },
//
//@todo: maybe use prefetch later
//    prefetch: {
//        url: '/ajax.php?action=keywords2&query=%%%',
//    },

        datumTokenizer: function (datum) {

            return Bloodhound.tokenizers.whitespace(datum.label);
        },
        queryTokenizer: Bloodhound.tokenizers.whitespace

    });

    keywordEngine.initialize();

    var tokenfieldKeywords = $('#tokenfield-keywords').tokenfield({
        createTokensOnBlur: true,
        typeahead: [
            {
                hint: false,
                minLength: 0,
                highlight: true
            }, {
                displayKey: 'label',
                source: keywordEngine.ttAdapter(),
                limit: 150,
                templates: {
                    suggestion: function (keywordEngine) {
                        return '<span>' + keywordEngine.label + '</span> ';
                    },
                }
            }]

    }).on('tokenfield:createtoken', function (event) {
        var existingTokens = $(this).tokenfield('getTokens');
        $.each(existingTokens, function (index, token) {
            if (token.value === event.attrs.value)
                event.preventDefault();
        });
    });

    if (typeof tokenfieldKeywords.data('bs.tokenfield') !== typeof undefined) {
        tokenfieldKeywords.data('bs.tokenfield').$input
            .on('typeahead:asyncsent', function () {
                $(this).closest('.form-control').addClass('typeahead-spinner');
            })
            .on('typeahead:asynccancel typeahead:asyncreceive', function () {
                $(this).closest('.form-control').removeClass('typeahead-spinner');
            });
    }

    /**
     * if keywords were in the last request repopulate the tokenfield with them
     */
    if ($('#tokenfield-keywords').length) {

        var queries = {};
        $.each(document.location.search.substr(1).split('&'), function (c, q) {
            if (typeof q != "undefined" && q !== '') {
                var i = q.split('=');
                queries[i[0].toString()] = i[1].toString();
                return queries;
            }
        });

        if (typeof queries.keywords !== "undefined") {
            var keywords = queries.keywords.replace(/%2B/g, '{^}'); //insert placeholder
            keywords = decodeURIComponent(keywords).replace(/\+/g, ' ').replace(/{\^}/g, '+').split(',');
            var i;
            for (i = 0; i < keywords.length; ++i) {
                $('#tokenfield-keywords').tokenfield('createToken', keywords[i]);
            }
        }
    }

    /**
     * css work around for map search form
     */
    $('.token-label').css({
        'max-width': 'none'
    });
})();
